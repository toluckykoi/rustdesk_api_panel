package api

import (
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/global"
	"github.com/lejianwen/rustdesk-api/v2/http/request/api"
	"github.com/lejianwen/rustdesk-api/v2/http/response"
	apiResp "github.com/lejianwen/rustdesk-api/v2/http/response/api"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/service"
	"github.com/lejianwen/rustdesk-api/v2/utils"
	"github.com/nicksnyder/go-i18n/v2/i18n"
)

type Oauth struct {
}

// oauthErrBody 生成内层 body 的 JSON 字符串, 避免翻译文案中的特殊字符破坏 JSON
func oauthErrBody(msg string) string {
	b, _ := json.Marshal(gin.H{"error": msg})
	return string(b)
}

// oauth 登录完成后缓存保留时长(秒): 供发起方(客户端/SPA)在此窗口内轮询兑换, 之前是永久保存
const oauthLoginCacheTTL = 300

// OidcAuth
// @Tags Oauth
// @Summary OidcAuth
// @Description OidcAuth
// @Accept  json
// @Produce  json
// @Success 200 {object} apiResp.LoginRes
// @Failure 500 {object} response.ErrorResponse
// @Router /oidc/auth [post]
func (o *Oauth) OidcAuth(c *gin.Context) {
	f := &api.OidcAuthRequest{}
	err := c.ShouldBindJSON(&f)
	if err != nil {
		response.Error(c, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	// 未认证入口: 限制进入 OAuth 缓存的字段长度, 防止超长设备信息占用内存
	if len(f.Op) > 32 || len(f.Id) > 64 || len(f.Uuid) > 128 ||
		len(f.DeviceInfo.Type) > 32 || len(f.DeviceInfo.Name) > 255 || len(f.DeviceInfo.Os) > 64 {
		response.Error(c, response.TranslateMsg(c, "ParamsError"))
		return
	}

	oauthService := service.AllService.OauthService

	err, state, verifier, nonce, url := oauthService.BeginAuth(f.Op)
	if err != nil {
		response.Error(c, response.TranslateMsg(c, err.Error()))
		return
	}

	loginToken := ""
	if f.DeviceInfo.Type == model.LoginLogClientWebAdmin {
		// 管理端 OIDC 由浏览器发起: 把 state 绑定到发起登录的浏览器,
		// /auth-query 必须带同一 HttpOnly cookie, 防止 state 泄露后被换走 token。
		loginToken = utils.RandomString(32)
	}
	// 通过 /s/<code>/ 显式接入时记录目标服务端:
	// 自动注册的账号归属该服务端, 轮询兑换时也要求是同一服务端, 防止 state 跨服务端使用
	srvId := uint(0)
	if srv, explicit := service.AllService.ServerService.ExplicitServer(c); explicit {
		srvId = srv.Id
	}
	service.AllService.OauthService.SetOauthCache(state, &service.OauthCacheItem{
		Action:     service.OauthActionTypeLogin,
		Id:         f.Id,
		Op:         f.Op,
		Uuid:       f.Uuid,
		DeviceName: f.DeviceInfo.Name,
		DeviceOs:   f.DeviceInfo.Os,
		DeviceType: f.DeviceInfo.Type,
		ServerId:   srvId,
		Verifier:   verifier,
		Nonce:      nonce,
		LoginToken: loginToken,
	}, 5*60)
	if loginToken != "" {
		service.SetOauthBindCookie(c, loginToken, 5*60)
	}
	//fmt.Println("code url", code, url)
	c.JSON(http.StatusOK, gin.H{
		"code": state,
		"url":  url,
	})
}

func (o *Oauth) OidcAuthQueryPre(c *gin.Context) (*model.User, *model.UserToken, string) {
	var u *model.User
	var ut *model.UserToken
	var token string
	q := &api.OidcAuthQuery{}

	// 解析查询参数并处理错误
	if err := c.ShouldBindQuery(q); err != nil {
		response.Error(c, response.TranslateMsg(c, "ParamsError")+": "+err.Error())
		return nil, nil, ""
	}

	// 未认证轮询入口: 限制查询参数长度, 避免超长 state/设备信息占用内存
	if len(q.Code) > 128 || len(q.Id) > 64 || len(q.Uuid) > 128 {
		response.Error(c, response.TranslateMsg(c, "ParamsError"))
		return nil, nil, ""
	}

	// 获取 OAuth 缓存
	v := service.AllService.OauthService.GetOauthCache(q.Code)
	if v == nil {
		// rustdesk 桌面客户端要求 {"body": "<json string>"} 包装(src/hbbs_http/account.rs OidcSession::query),
		// webclient/admin 读取顶层字段, 两者兼容
		errMsg := response.TranslateMsg(c, "OauthExpired")
		c.JSON(http.StatusBadRequest, gin.H{
			"error": errMsg,
			"body":  oauthErrBody(errMsg),
		})
		return nil, nil, ""
	}

	// 只有 login 流程的 state 可以兑换登录令牌。
	// bind 流程在 ToBind 阶段就已写入 UserId, 若不校验 Action, 绑定 state 会被
	// 轮询接口直接兑换成该用户的登录令牌(账号接管)
	if v.Action != service.OauthActionTypeLogin {
		errMsg := response.TranslateMsg(c, "OauthExpired")
		c.JSON(http.StatusBadRequest, gin.H{
			"error": errMsg,
			"body":  oauthErrBody(errMsg),
		})
		return nil, nil, ""
	}

	// webadmin 登录把 state 绑定到发起登录的浏览器: 域名下任意已登录用户或
	// 拿到 state 的第三方都不能仅凭 state 兑换令牌(防止 URL/Referer/历史泄露)。
	if v.DeviceType == model.LoginLogClientWebAdmin {
		ck, ckErr := c.Cookie(service.OauthBindCookieName)
		if v.LoginToken == "" || ckErr != nil || ck == "" ||
			subtle.ConstantTimeCompare([]byte(ck), []byte(v.LoginToken)) != 1 {
			errMsg := response.TranslateMsg(c, "OauthExpired")
			c.JSON(http.StatusBadRequest, gin.H{"error": errMsg, "body": oauthErrBody(errMsg)})
			return nil, nil, ""
		}
	}

	// 如果 UserId 为 0，说明还在授权中
	if v.UserId == 0 {
		//fix: 1.4.2 webclient oidc
		// rustdesk 桌面端对 body 内层的 "No authed oidc is found" 会忽略并继续轮询(account.rs query_task)
		c.JSON(http.StatusOK, gin.H{
			"message": "Authorization in progress, please login and bind",
			"error":   "No authed oidc is found",
			"body":    `{"error":"No authed oidc is found"}`,
		})
		return nil, nil, ""
	}

	// webauth(客户端授权登录)发起时登记了设备 id/uuid, 轮询必须携带一致的 id/uuid,
	// 防止 state 泄露(日志/Referer/浏览器历史)后被第三方冒领 token;
	// 浏览器(SPA)发起的 OIDC 登录没有设备 id/uuid, 不做校验
	if v.Op == model.OauthTypeWebauth && (q.Id != v.Id || q.Uuid != v.Uuid) {
		errMsg := response.TranslateMsg(c, "OauthExpired")
		c.JSON(http.StatusBadRequest, gin.H{
			"error": errMsg,
			"body":  oauthErrBody(errMsg),
		})
		return nil, nil, ""
	}

	// 获取用户信息
	u = service.AllService.UserService.InfoById(v.UserId)
	if u == nil || u.Id == 0 {
		errMsg := response.TranslateMsg(c, "UserNotFound")
		c.JSON(http.StatusBadRequest, gin.H{
			"error": errMsg,
			"body":  oauthErrBody(errMsg),
		})
		return nil, nil, ""
	}
	// 被禁用的账号不允许通过 OAuth 换到可用令牌
	if !service.AllService.UserService.CheckUserEnable(u) {
		errMsg := response.TranslateMsg(c, "UserDisabled")
		c.JSON(http.StatusBadRequest, gin.H{
			"error": errMsg,
			"body":  oauthErrBody(errMsg),
		})
		return nil, nil, ""
	}
	// 所属服务端被禁用或与显式指定的服务端不一致时不允许登录
	srvSvc := service.AllService.ServerService
	if !srvSvc.UserServerEnabled(u) {
		errMsg := response.TranslateMsg(c, "ServerDisabled")
		c.JSON(http.StatusBadRequest, gin.H{"error": errMsg, "body": oauthErrBody(errMsg)})
		return nil, nil, ""
	}
	srvId := uint(0)
	if srv, explicit := srvSvc.ExplicitServer(c); explicit {
		srvId = srv.Id
		// state 在另一个显式服务端下发起时不允许跨服务端兑换
		if v.ServerId != 0 && v.ServerId != srv.Id {
			errMsg := response.TranslateMsg(c, "NoAccess")
			c.JSON(http.StatusBadRequest, gin.H{"error": errMsg, "body": oauthErrBody(errMsg)})
			return nil, nil, ""
		}
		if !srvSvc.IsSuperAdmin(u) && srvSvc.UserServerId(u) != srv.Id {
			errMsg := response.TranslateMsg(c, "NoAccess")
			c.JSON(http.StatusBadRequest, gin.H{"error": errMsg, "body": oauthErrBody(errMsg)})
			return nil, nil, ""
		}
	} else if v.ServerId != 0 {
		// state 是在显式服务端下发起, 必须回到同一服务端前缀兑换
		errMsg := response.TranslateMsg(c, "NoAccess")
		c.JSON(http.StatusBadRequest, gin.H{"error": errMsg, "body": oauthErrBody(errMsg)})
		return nil, nil, ""
	}

	// 删除 OAuth 缓存
	service.AllService.OauthService.DeleteOauthCache(q.Code)

	// 创建登录日志并生成用户令牌
	ut, token = service.AllService.UserService.Login(u, &model.LoginLog{
		UserId:   u.Id,
		ServerId: srvId,
		Client:   v.DeviceType,
		DeviceId: v.Id,
		Uuid:     v.Uuid,
		Ip:       c.ClientIP(),
		Type:     model.LoginLogTypeOauth,
		Platform: v.DeviceOs,
	})

	if ut == nil {
		response.Error(c, response.TranslateMsg(c, "LoginFailed"))
		return nil, nil, ""
	}

	if v.DeviceType == model.LoginLogClientWebAdmin {
		// 一次性登录 state 已消费, 清除浏览器绑定 cookie
		service.SetOauthBindCookie(c, "", -1)
	}
	// 返回用户令牌
	return u, ut, token
}

// OidcAuthQuery
// @Tags Oauth
// @Summary OidcAuthQuery
// @Description OidcAuthQuery
// @Accept  json
// @Produce  json
// @Success 200 {object} apiResp.LoginRes
// @Failure 500 {object} response.ErrorResponse
// @Router /oidc/auth-query [get]
func (o *Oauth) OidcAuthQuery(c *gin.Context) {
	u, ut, token := o.OidcAuthQueryPre(c)
	if u == nil || ut == nil {
		return
	}
	// 顶层保留 LoginRes 字段(webclient 兼容), body 为其 JSON 字符串
	// (rustdesk 桌面端 OidcSession::query 要求 {"body": ...} 包装)
	c.JSON(http.StatusOK, (&apiResp.LoginRes{
		AccessToken: token,
		Type:        "access_token",
		User:        *(&apiResp.UserPayload{}).FromUser(u),
	}).WithBody())
}

// OauthCallback 回调
// @Tags Oauth
// @Summary OauthCallback
// @Description OauthCallback
// @Accept  json
// @Produce  json
// @Success 200 {object} apiResp.LoginRes
// @Failure 500 {object} response.ErrorResponse
// @Router /oidc/callback [get]
func (o *Oauth) OauthCallback(c *gin.Context) {
	state := c.Query("state")
	if state == "" || len(state) > 128 {
		c.HTML(http.StatusOK, "oauth_fail.html", gin.H{
			"message":     "ParamIsEmpty",
			"sub_message": "state",
		})
		return
	}
	cacheKey := state
	oauthService := service.AllService.OauthService
	//从缓存中获取
	oauthCache := oauthService.GetOauthCache(cacheKey)
	if oauthCache == nil {
		c.HTML(http.StatusOK, "oauth_fail.html", gin.H{
			"message": "OauthExpired",
		})
		return
	}
	nonce := oauthCache.Nonce
	op := oauthCache.Op
	action := oauthCache.Action
	verifier := oauthCache.Verifier
	var user *model.User
	// 获取用户信息
	code := c.Query("code")
	if len(code) > 4096 {
		c.HTML(http.StatusOK, "oauth_fail.html", gin.H{"message": "ParamsError"})
		return
	}
	err, oauthUser := oauthService.Callback(code, verifier, op, nonce)
	if err != nil {
		c.HTML(http.StatusOK, "oauth_fail.html", gin.H{
			"message":     "OauthFailed",
			"sub_message": err.Error(),
		})
		return
	}
	userId := oauthCache.UserId
	openid := oauthUser.OpenId
	if action == service.OauthActionTypeBind {
		// 绑定流程必须由发起绑定的同一浏览器完成: 回调是无认证的顶层跳转,
		// 仅凭 state 无法证明回调者就是发起者, 否则 state 泄露后可用攻击者
		// 自己的 OAuth code 把攻击者身份绑到受害者账号。
		ck, ckErr := c.Cookie(service.OauthBindCookieName)
		if ckErr != nil || ck == "" || oauthCache.BindToken == "" ||
			subtle.ConstantTimeCompare([]byte(ck), []byte(oauthCache.BindToken)) != 1 {
			c.HTML(http.StatusOK, "oauth_fail.html", gin.H{
				"message": "OauthExpired",
			})
			return
		}
		// 检查此openid是否已经绑定过
		utr := oauthService.UserThirdInfo(op, openid)
		if utr.UserId > 0 {
			c.HTML(http.StatusOK, "oauth_fail.html", gin.H{
				"message": "OauthHasBindOtherUser",
			})
			return
		}
		//绑定
		user = service.AllService.UserService.InfoById(userId)
		if user == nil || user.Id == 0 {
			c.HTML(http.StatusOK, "oauth_fail.html", gin.H{
				"message": "ItemNotFound",
			})
			return
		}
		//绑定
		err := oauthService.BindOauthUser(userId, oauthUser, op)
		if err != nil {
			c.HTML(http.StatusOK, "oauth_fail.html", gin.H{
				"message": "BindFail",
			})
			return
		}
		// 绑定 state 一次性消费, 并立即清除绑定 cookie
		oauthService.DeleteOauthCache(cacheKey)
		service.SetOauthBindCookie(c, "", -1)
		c.HTML(http.StatusOK, "oauth_success.html", gin.H{
			"message": "BindSuccess",
		})
		return

	} else if action == service.OauthActionTypeLogin {
		//登录
		if userId != 0 {
			c.HTML(http.StatusOK, "oauth_fail.html", gin.H{
				"message": "OauthHasBeenSuccess",
			})
			return
		}
		user = service.AllService.UserService.InfoByOauthId(op, openid)
		if user == nil {
			oauthConfig := oauthService.InfoByOp(op)
			// AutoRegister 可能为 nil(历史数据/未传该字段创建), 避免 nil 指针 panic 导致该 provider 无法登录
			if oauthConfig == nil || oauthConfig.AutoRegister == nil || !*oauthConfig.AutoRegister {
				//c.String(http.StatusInternalServerError, "还未绑定用户，请先绑定")
				// 复制后写回(缓存条目被并发读取, 不能原地修改);
				// 同时生成一次性绑定令牌写入 HttpOnly cookie:
				// bindConfirm 必须来自完成本次回调的同一浏览器, 防止钓鱼者
				// 以自己的第三方身份诱导受害者确认绑定(P1 变体B)
				nv := *oauthCache
				nv.UpdateFromOauthUser(oauthUser)
				nv.BindToken = utils.RandomString(32)
				oauthService.SetOauthCache(cacheKey, &nv, oauthLoginCacheTTL)
				service.SetOauthBindCookie(c, nv.BindToken, int(oauthLoginCacheTTL))
				c.Redirect(http.StatusFound, "/_admin/#/oauth/bind/"+cacheKey)
				return
			}

			//自动注册(显式服务端下首登时归属该服务端)
			err, user = service.AllService.UserService.RegisterByOauthToServer(oauthUser, op, oauthCache.ServerId)
			if err != nil || user == nil || user.Id == 0 {
				msg := "OauthFailed"
				if err != nil {
					msg = err.Error()
				}
				c.HTML(http.StatusOK, "oauth_fail.html", gin.H{
					"message": msg,
				})
				return
			}
		}
		// 复制后写回, 避免与轮询/确认请求并发读写同一缓存条目
		nv := *oauthCache
		nv.UserId = user.Id
		if nv.DeviceType == model.LoginLogClientWebAdmin {
			// 关键: 把兑换凭证重新绑定到“完成 OAuth 回调的浏览器”。
			// 发起登录的浏览器(可能是攻击者)持有的旧 cookie 会因此失效,
			// 从而阻断“攻击者发起 state -> 诱导管理员完成授权 -> 攻击者轮询”的设备码钓鱼。
			nv.LoginToken = utils.RandomString(32)
		}
		// 登录完成后只保留有限窗口供发起方轮询兑换, 不再永久保存
		oauthService.SetOauthCache(cacheKey, &nv, oauthLoginCacheTTL)
		// 如果是webadmin，登录成功后跳转到webadmin
		if oauthCache.DeviceType == model.LoginLogClientWebAdmin {
			service.SetOauthBindCookie(c, nv.LoginToken, int(oauthLoginCacheTTL))
			/*service.AllService.UserService.Login(u, &model.LoginLog{
				UserId:   u.Id,
				Client:   "webadmin",
				Uuid:     "", //must be empty
				Ip:       c.ClientIP(),
				Type:     model.LoginLogTypeOauth,
				Platform: oauthService.DeviceOs,
			})*/
			c.Redirect(http.StatusFound, "/_admin/#/")
			return
		}
		c.HTML(http.StatusOK, "oauth_success.html", gin.H{
			"message": "OauthSuccess",
		})
		return
	} else {
		c.HTML(http.StatusOK, "oauth_fail.html", gin.H{
			"message": "ParamsError",
		})
		return
	}

}

type MessageParams struct {
	Lang  string `json:"lang" form:"lang"`
	Title string `json:"title" form:"title"`
	Msg   string `json:"msg" form:"msg"`
}

func (o *Oauth) Message(c *gin.Context) {
	mp := &MessageParams{}
	if err := c.ShouldBindQuery(mp); err != nil {
		return
	}
	// 未认证接口: 限制 lang/key 长度, 防止按任意 lang 创建/缓存过多本地化实例
	if len(mp.Lang) > 16 || len(mp.Title) > 128 || len(mp.Msg) > 128 {
		return
	}
	localizer := global.Localizer(mp.Lang)
	res := ""
	if mp.Title != "" {
		title, err := localizer.LocalizeMessage(&i18n.Message{
			ID: mp.Title,
		})
		if err == nil {
			// 使用 JS 字符串字面量转义, 避免翻译文本中的引号/换行破坏脚本
			res = utils.StringConcat(";title=", strconv.Quote(title), ";")
		}

	}
	if mp.Msg != "" {
		msg, err := localizer.LocalizeMessage(&i18n.Message{
			ID: mp.Msg,
		})
		if err == nil {
			res = utils.StringConcat(res, "msg = ", strconv.Quote(msg), ";")
		}
	}

	//返回js内容
	c.Header("Content-Type", "application/javascript")
	c.Header("X-Content-Type-Options", "nosniff")
	c.String(http.StatusOK, res)
}
