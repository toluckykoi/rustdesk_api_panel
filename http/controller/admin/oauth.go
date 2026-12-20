package admin

import (
	"crypto/subtle"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/global"
	"github.com/lejianwen/rustdesk-api/v2/http/request/admin"
	adminReq "github.com/lejianwen/rustdesk-api/v2/http/request/admin"
	"github.com/lejianwen/rustdesk-api/v2/http/response"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/service"
	"github.com/lejianwen/rustdesk-api/v2/utils"
)

type Oauth struct {
}

// oauth 确认后的缓存保留时长(秒): 供发起方(客户端/SPA)在此窗口内轮询兑换, 之前是永久保存
const oauthConfirmCacheTTL = 120

// Info
func (o *Oauth) Info(c *gin.Context) {
	code := c.Query("code")
	if code == "" || len(code) > 128 {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError"))
		return
	}
	v := service.AllService.OauthService.GetOauthCache(code)
	if v == nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ItemNotFound"))
		return
	}
	// state 可能出现在 URL/Referer/历史记录中, 只允许发起者本人查看
	// (登录确认前 UserId=0; 确认后只允许确认者查看), 防止泄露邮箱/用户名。
	cur := service.AllService.UserService.CurUser(c)
	if cur == nil || cur.Id == 0 {
		response.Fail(c, 101, response.TranslateMsg(c, "UserNotFound"))
		return
	}
	if v.UserId != 0 && v.UserId != cur.Id {
		response.Fail(c, 101, response.TranslateMsg(c, "NoAccess"))
		return
	}
	// webadmin 登录/绑定 state 还必须证明来自发起流程的浏览器, 否则仅凭泄露的
	// state 就能读到第三方账号的邮箱/用户名。
	// 登录→绑定流程中 OauthCallback 会把同一个 cookie 覆盖成 BindToken,
	// 因此这里优先校验 BindToken; 纯登录流程则校验 LoginToken。
	expectedToken := v.LoginToken
	if v.BindToken != "" {
		expectedToken = v.BindToken
	}
	if expectedToken != "" {
		ck, ckErr := c.Cookie(service.OauthBindCookieName)
		if ckErr != nil || ck == "" ||
			subtle.ConstantTimeCompare([]byte(ck), []byte(expectedToken)) != 1 {
			response.Fail(c, 101, response.TranslateMsg(c, "OauthExpired"))
			return
		}
	}
	// 仅返回展示所需字段, 不泄露 PKCE verifier/nonce/open_id 等敏感信息
	response.Success(c, gin.H{
		"action":      v.Action,
		"op":          v.Op,
		"id":          v.Id,
		"uuid":        v.Uuid,
		"device_name": v.DeviceName,
		"device_os":   v.DeviceOs,
		"device_type": v.DeviceType,
		"username":    v.Username,
		"name":        v.Name,
		"email":       v.Email,
		"user_id":     v.UserId,
	})
}

func (o *Oauth) ToBind(c *gin.Context) {
	f := &adminReq.BindOauthForm{}
	err := c.ShouldBindJSON(f)
	if err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	u := service.AllService.UserService.CurUser(c)

	utr := service.AllService.UserService.UserThirdInfo(u.Id, f.Op)
	if utr.Id > 0 {
		response.Fail(c, 101, response.TranslateMsg(c, "OauthHasBindOtherUser"))
		return
	}

	err, state, verifier, nonce, url := service.AllService.OauthService.BeginAuth(f.Op)
	if err != nil {
		response.Error(c, response.TranslateMsg(c, err.Error()))
		return
	}

	// 绑定 state 必须绑定到发起绑定的浏览器: 回调是无认证的顶层跳转,
	// 若不校验浏览器, state 泄露(URL/Referer/历史记录)后攻击者可用自己的
	// OAuth code 完成回调, 把攻击者的第三方身份绑到受害者账号上。
	bindToken := utils.RandomString(32)
	service.AllService.OauthService.SetOauthCache(state, &service.OauthCacheItem{
		Action:    service.OauthActionTypeBind,
		Op:        f.Op,
		UserId:    u.Id,
		Verifier:  verifier,
		Nonce:     nonce,
		BindToken: bindToken,
	}, 5*60)
	service.SetOauthBindCookie(c, bindToken, 5*60)

	response.Success(c, gin.H{
		"code": state,
		"url":  url,
	})
}

// Confirm 确认授权登录
func (o *Oauth) Confirm(c *gin.Context) {
	j := &adminReq.OauthConfirmForm{}
	err := c.ShouldBindJSON(j)
	if err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	if j.Code == "" || len(j.Code) > 128 {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError"))
		return
	}
	v := service.AllService.OauthService.GetOauthCache(j.Code)
	if v == nil {
		response.Fail(c, 101, response.TranslateMsg(c, "OauthExpired"))
		return
	}
	// 仅允许"待确认登录"的 state: 防止把他人发起的绑定流程确认成登录,
	// 也防止对已完成登录的 state 再次确认覆盖归属(认证一个 state 只能消费一次)
	if v.Action != service.OauthActionTypeLogin {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError"))
		return
	}
	if v.UserId != 0 {
		response.Fail(c, 101, response.TranslateMsg(c, "OauthHasBeenSuccess"))
		return
	}
	// webadmin 的 state 与发起浏览器绑定: 确认操作必须来自发起 OidcAuth 的同一浏览器。
	// 否则攻击者可在自己的浏览器发起 state, 再诱导已登录管理员确认, 最后用自己的
	// cookie 轮询兑换管理员 token(设备码钓鱼)。
	if v.DeviceType == model.LoginLogClientWebAdmin {
		ck, ckErr := c.Cookie(service.OauthBindCookieName)
		if v.LoginToken == "" || ckErr != nil || ck == "" ||
			subtle.ConstantTimeCompare([]byte(ck), []byte(v.LoginToken)) != 1 {
			response.Fail(c, 101, response.TranslateMsg(c, "OauthExpired"))
			return
		}
	}
	u := service.AllService.UserService.CurUser(c)
	if u == nil || u.Id == 0 {
		response.Fail(c, 101, response.TranslateMsg(c, "UserNotFound"))
		return
	}
	// 复制后写回(缓存条目被轮询/确认请求并发读取, 不能原地修改)
	nv := *v
	nv.UserId = u.Id
	// 确认后只保留有限窗口供发起方轮询兑换, 不再永久保存
	service.AllService.OauthService.SetOauthCache(j.Code, &nv, oauthConfirmCacheTTL)
	// 响应不回传 verifier/nonce 等敏感字段(与 Info 脱敏口径一致)
	response.Success(c, gin.H{
		"action":      nv.Action,
		"op":          nv.Op,
		"id":          nv.Id,
		"uuid":        nv.Uuid,
		"device_name": nv.DeviceName,
		"device_os":   nv.DeviceOs,
		"device_type": nv.DeviceType,
		"user_id":     nv.UserId,
	})
}

func (o *Oauth) BindConfirm(c *gin.Context) {
	j := &adminReq.OauthConfirmForm{}
	err := c.ShouldBindJSON(j)
	if err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	if j.Code == "" || len(j.Code) > 128 {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError"))
		return
	}
	oauthService := service.AllService.OauthService
	oauthCache := oauthService.GetOauthCache(j.Code)
	if oauthCache == nil {
		response.Fail(c, 101, response.TranslateMsg(c, "OauthExpired"))
		return
	}
	// 本接口只服务"登录→绑定"流程: 该流程的 state 由 OidcAuth 以 login Action 创建,
	// 第三方回调完成后回填 OpenId 仍为 login Action, 前端绑定页调用本接口完成绑定
	// (ToBind 的 bind Action 流程由回调直接绑定, 不经过这里)
	if oauthCache.Action != service.OauthActionTypeLogin {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError"))
		return
	}
	// 一个 state 只能绑定一次
	if oauthCache.UserId != 0 {
		response.Fail(c, 101, response.TranslateMsg(c, "OauthHasBeenSuccess"))
		return
	}
	// 尚未完成第三方回调的状态没有可绑定的身份(纯待登录 state), 拒绝
	if oauthCache.OpenId == "" || oauthCache.BindToken == "" {
		response.Fail(c, 101, response.TranslateMsg(c, "OauthExpired"))
		return
	}
	// 一次性绑定令牌校验: bindConfirm 必须来自完成第三方回调的同一浏览器,
	// 防止攻击者以自己的身份走完回调后诱导受害者确认绑定(钓鱼绑定)
	ck, err := c.Cookie(service.OauthBindCookieName)
	if err != nil || ck == "" ||
		subtle.ConstantTimeCompare([]byte(ck), []byte(oauthCache.BindToken)) != 1 {
		response.Fail(c, 101, response.TranslateMsg(c, "OauthExpired"))
		return
	}
	// 待绑定的第三方身份已被其他账号绑定时拒绝
	if utr := oauthService.UserThirdInfo(oauthCache.Op, oauthCache.OpenId); utr.UserId > 0 {
		response.Fail(c, 101, response.TranslateMsg(c, "OauthHasBindOtherUser"))
		return
	}
	oauthUser := oauthCache.ToOauthUser()
	user := service.AllService.UserService.CurUser(c)
	if user == nil || user.Id == 0 {
		response.Fail(c, 101, response.TranslateMsg(c, "UserNotFound"))
		return
	}
	err = oauthService.BindOauthUser(user.Id, oauthUser, oauthCache.Op)
	if err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "BindFail"))
		return
	}

	// 绑定完成后立即消费 state。不能把 UserId 写回缓存: 该 state 的 Action 仍是
	// login, /api/oidc/auth-query 见到 UserId!=0 会直接签发该用户的登录令牌,
	// 知道 code 的人(URL/Referer/历史记录)即可在无 cookie 的情况下冒领令牌。
	nv := *oauthCache
	nv.UserId = user.Id
	nv.BindToken = ""
	oauthService.DeleteOauthCache(j.Code)
	// 绑定完成, 立即清除绑定 cookie
	service.SetOauthBindCookie(c, "", -1)
	// 响应不回传 verifier/nonce 等敏感字段
	response.Success(c, gin.H{
		"action":      nv.Action,
		"op":          nv.Op,
		"user_id":     nv.UserId,
		"device_type": nv.DeviceType,
	})
}

func (o *Oauth) Unbind(c *gin.Context) {
	f := &adminReq.UnBindOauthForm{}
	err := c.ShouldBindJSON(f)
	if err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	u := service.AllService.UserService.CurUser(c)
	if u == nil || u.Id == 0 {
		response.Fail(c, 101, response.TranslateMsg(c, "UserNotFound"))
		return
	}
	if f.Op == "" || len(f.Op) > 32 {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError"))
		return
	}
	utr := service.AllService.UserService.UserThirdInfo(u.Id, f.Op)
	if utr.Id == 0 {
		response.Fail(c, 101, response.TranslateMsg(c, "ItemNotFound"))
		return
	}
	err = service.AllService.OauthService.UnBindOauthUser(u.Id, f.Op)
	if err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "OperationFailed")+err.Error())
		return
	}
	response.Success(c, nil)
}

// maskedSecret client_secret 脱敏占位值: 更新时提交该值表示不修改
const maskedSecret = "******"

// Detail Oauth
// @Tags Oauth
// @Summary Oauth详情
// @Description Oauth详情
// @Accept  json
// @Produce  json
// @Param id path int true "ID"
// @Success 200 {object} response.Response{data=model.Oauth}
// @Failure 500 {object} response.Response
// @Router /admin/oauth/detail/{id} [get]
// @Security token
func (o *Oauth) Detail(c *gin.Context) {
	id := c.Param("id")
	iid, _ := strconv.Atoi(id)
	u := service.AllService.OauthService.InfoById(uint(iid))
	if u.Id > 0 {
		// 脱敏: 不回显完整 client_secret
		u.ClientSecret = maskedSecret
		response.Success(c, u)
		return
	}
	response.Fail(c, 101, response.TranslateMsg(c, "ItemNotFound"))
	return
}

// Create 创建Oauth
// @Tags Oauth
// @Summary 创建Oauth
// @Description 创建Oauth
// @Accept  json
// @Produce  json
// @Param body body admin.OauthForm true "Oauth信息"
// @Success 200 {object} response.Response{data=model.Oauth}
// @Failure 500 {object} response.Response
// @Router /admin/oauth/create [post]
// @Security token
func (o *Oauth) Create(c *gin.Context) {
	if !requireSuperAdmin(c) {
		return
	}
	f := &admin.OauthForm{}
	if err := c.ShouldBindJSON(f); err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	errList := global.Validator.ValidStruct(c, f)
	if len(errList) > 0 {
		response.Fail(c, 101, errList[0])
		return
	}
	u := f.ToOauth()
	err := u.FormatOauthInfo()
	if err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	ex := service.AllService.OauthService.InfoByOp(u.Op)
	if ex.Id > 0 {
		response.Fail(c, 101, response.TranslateMsg(c, "ItemExists"))
		return
	}
	err = service.AllService.OauthService.Create(u)
	if err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "OperationFailed")+err.Error())
		return
	}
	response.Success(c, nil)
}

// List 列表
// @Tags Oauth
// @Summary Oauth列表
// @Description Oauth列表
// @Accept  json
// @Produce  json
// @Param page query int false "页码"
// @Param page_size query int false "页大小"
// @Success 200 {object} response.Response{data=model.OauthList}
// @Failure 500 {object} response.Response
// @Router /admin/oauth/list [get]
// @Security token
func (o *Oauth) List(c *gin.Context) {
	query := &admin.PageQuery{}
	if err := c.ShouldBindQuery(query); err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	res := service.AllService.OauthService.List(query.Page, query.PageSize, nil)
	// 脱敏: 列表不返回完整 client_secret
	for _, oa := range res.Oauths {
		if oa.ClientSecret != "" {
			oa.ClientSecret = maskedSecret
		}
	}
	response.Success(c, res)
}

// Update 编辑
// @Tags Oauth
// @Summary Oauth编辑
// @Description Oauth编辑
// @Accept  json
// @Produce  json
// @Param body body admin.OauthForm true "Oauth信息"
// @Success 200 {object} response.Response{data=model.OauthList}
// @Failure 500 {object} response.Response
// @Router /admin/oauth/update [post]
// @Security token
func (o *Oauth) Update(c *gin.Context) {
	if !requireSuperAdmin(c) {
		return
	}
	f := &admin.OauthForm{}
	if err := c.ShouldBindJSON(f); err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	if f.Id == 0 {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError"))
		return
	}
	errList := global.Validator.ValidStruct(c, f)
	if len(errList) > 0 {
		response.Fail(c, 101, errList[0])
		return
	}
	u := f.ToOauth()
	// 先做与 Create 相同的规范化(trim oauth_type、补默认 op/issuer/pkce),
	// 再用规范化后的 op 查重, 避免 "github " 这类脏数据绕过重复校验。
	if err := u.FormatOauthInfo(); err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	// 同一 op 只能有一个 provider, 否则登录时无法确定使用哪条配置
	if ex := service.AllService.OauthService.InfoByOp(u.Op); ex.Id > 0 && ex.Id != u.Id {
		response.Fail(c, 101, response.TranslateMsg(c, "ItemExists"))
		return
	}
	if u.ClientSecret == maskedSecret {
		// 提交的是脱敏占位值, 表示未修改 secret, 保留原值
		ex := service.AllService.OauthService.InfoById(u.Id)
		if ex.Id > 0 {
			u.ClientSecret = ex.ClientSecret
		}
	}
	err := service.AllService.OauthService.Update(u)
	if err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "OperationFailed")+err.Error())
		return
	}
	response.Success(c, nil)
}

// Delete 删除
// @Tags Oauth
// @Summary Oauth删除
// @Description Oauth删除
// @Accept  json
// @Produce  json
// @Param body body admin.OauthForm true "Oauth信息"
// @Success 200 {object} response.Response
// @Failure 500 {object} response.Response
// @Router /admin/oauth/delete [post]
// @Security token
func (o *Oauth) Delete(c *gin.Context) {
	if !requireSuperAdmin(c) {
		return
	}
	f := &admin.OauthForm{}
	if err := c.ShouldBindJSON(f); err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	id := f.Id
	errList := global.Validator.ValidVar(c, id, "required,gt=0")
	if len(errList) > 0 {
		response.Fail(c, 101, errList[0])
		return
	}
	u := service.AllService.OauthService.InfoById(f.Id)
	if u.Id > 0 {
		err := service.AllService.OauthService.Delete(u)
		if err == nil {
			response.Success(c, nil)
			return
		}
		response.Fail(c, 101, err.Error())
		return
	}
	response.Fail(c, 101, response.TranslateMsg(c, "ItemNotFound"))
}
