package admin

import (
	"fmt"

	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/global"
	"github.com/lejianwen/rustdesk-api/v2/http/controller/api"
	"github.com/lejianwen/rustdesk-api/v2/http/request/admin"
	apiReq "github.com/lejianwen/rustdesk-api/v2/http/request/api"
	"github.com/lejianwen/rustdesk-api/v2/http/response"
	adResp "github.com/lejianwen/rustdesk-api/v2/http/response/admin"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/service"
	"github.com/lejianwen/rustdesk-api/v2/utils"
)

type Login struct {
}

// Login 登录
// @Tags 登录
// @Summary 登录
// @Description 登录
// @Accept  json
// @Produce  json
// @Param body body admin.Login true "登录信息"
// @Success 200 {object} response.Response{data=adResp.LoginPayload}
// @Failure 500 {object} response.Response
// @Router /admin/login [post]
// @Security token
func (ct *Login) Login(c *gin.Context) {
	if global.Config.App.DisablePwdLogin {
		response.Fail(c, 101, response.TranslateMsg(c, "PwdLoginDisabled"))
		return
	}

	// 检查登录限制
	loginLimiter := global.LoginLimiter
	clientIp := c.ClientIP()
	_, needCaptcha := loginLimiter.CheckSecurityStatus(clientIp)

	f := &admin.Login{}
	err := c.ShouldBindJSON(f)
	if err != nil {
		loginLimiter.RecordFailedLogin(clientIp, f.Username)
		global.Logger.Warn(fmt.Sprintf("Login Fail: %s %s %s", "ParamsError", c.RemoteIP(), clientIp))
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	// 未认证入口: 限制用户名/密码长度, 防止超长输入进入限流键/数据库查询
	if len(f.Username) > 255 || len(f.Password) > 1024 || len(f.Platform) > 64 ||
		len(f.Captcha) > 64 || len(f.CaptchaId) > 128 {
		loginLimiter.RecordFailedLogin(clientIp, f.Username)
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError"))
		return
	}

	errList := global.Validator.ValidStruct(c, f)
	if len(errList) > 0 {
		loginLimiter.RecordFailedLogin(clientIp, f.Username)
		global.Logger.Warn(fmt.Sprintf("Login Fail: %s %s %s", "ParamsError", c.RemoteIP(), clientIp))
		response.Fail(c, 101, errList[0])
		return
	}

	// 同时评估 IP 与用户名两个维度的失败次数(用户名维度防止轮换 IP 爆破同一账号)
	if banned, _ := loginLimiter.LoginSecurityStatus(clientIp, f.Username); banned {
		response.Fail(c, 101, response.TranslateMsg(c, "LoginBanned"))
		return
	}
	_, needCaptcha = loginLimiter.LoginSecurityStatus(clientIp, f.Username)

	// 检查是否需要验证码
	if needCaptcha {
		if f.CaptchaId == "" || f.Captcha == "" || !loginLimiter.VerifyCaptcha(f.CaptchaId, f.Captcha) {
			// 验证码失败同样计入失败次数, 防止无限次换验证码暴力尝试
			loginLimiter.RecordFailedLogin(clientIp, f.Username)
			response.Fail(c, 101, response.TranslateMsg(c, "CaptchaError"))
			return
		}
	}

	u := service.AllService.UserService.InfoByUsernamePassword(f.Username, f.Password)

	if u.Id == 0 {
		global.Logger.Warn(fmt.Sprintf("Login Fail: %s %s %s", "UsernameOrPasswordError", c.RemoteIP(), clientIp))
		loginLimiter.RecordFailedLogin(clientIp, f.Username)
		if _, needCaptcha = loginLimiter.LoginSecurityStatus(clientIp, f.Username); needCaptcha {
			response.Fail(c, 110, response.TranslateMsg(c, "UsernameOrPasswordError"))
		} else {
			response.Fail(c, 101, response.TranslateMsg(c, "UsernameOrPasswordError"))
		}
		return
	}

	if !service.AllService.UserService.CheckUserEnable(u) {
		// 禁用账号同样计入失败次数, 防止无限猜测密码后等账号启用再登录
		loginLimiter.RecordFailedLogin(clientIp, f.Username)
		// 本次失败可能刚好达到验证码阈值, 需重新计算, 否则前端不会拉取验证码
		if _, needCaptcha = loginLimiter.LoginSecurityStatus(clientIp, f.Username); needCaptcha {
			response.Fail(c, 110, response.TranslateMsg(c, "UserDisabled"))
			return
		}
		response.Fail(c, 101, response.TranslateMsg(c, "UserDisabled"))
		return
	}

	if !service.AllService.ServerService.UserServerEnabled(u) {
		loginLimiter.RecordFailedLogin(clientIp, f.Username)
		response.Fail(c, 101, response.TranslateMsg(c, "ServerDisabled"))
		return
	}

	ut, token := service.AllService.UserService.Login(u, &model.LoginLog{
		UserId:   u.Id,
		Client:   model.LoginLogClientWebAdmin,
		Uuid:     "", //must be empty
		Ip:       clientIp,
		Type:     model.LoginLogTypeAccount,
		Platform: f.Platform,
	})

	if ut == nil {
		response.Fail(c, 101, response.TranslateMsg(c, "LoginFailed"))
		return
	}
	// 登录成功，清除登录限制
	loginLimiter.RemoveLoginAttempts(clientIp, f.Username)
	responseLoginSuccess(c, u, token)
}
func (ct *Login) Captcha(c *gin.Context) {
	loginLimiter := global.LoginLimiter
	clientIp := c.ClientIP()
	banned, _ := loginLimiter.CheckSecurityStatus(clientIp)
	if banned {
		response.Fail(c, 101, response.TranslateMsg(c, "LoginBanned"))
		return
	}
	// 只要未被封禁就允许签发验证码:
	// 用户名维度的失败次数也会触发验证码(LoginSecurityStatus), 但该端点拿不到用户名,
	// 若在这里按 IP 的 needCaptcha 拒绝, 干净 IP 会取不到验证码导致合法用户无法登录。
	// 签发频率由路由上的 IPRateLimit(30/min) 限制。
	err, captcha := loginLimiter.RequireCaptcha()
	if err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "CaptchaError")+err.Error())
		return
	}
	err, b64 := loginLimiter.DrawCaptcha(captcha.Content)
	if err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "CaptchaError")+err.Error())
		return
	}
	response.Success(c, gin.H{
		"captcha": gin.H{
			"id":  captcha.Id,
			"b64": b64,
		},
	})
}

// Logout 登出
// @Tags 登录
// @Summary 登出
// @Description 登出
// @Accept  json
// @Produce  json
// @Success 200 {object} response.Response
// @Failure 500 {object} response.Response
// @Router /admin/logout [post]
func (ct *Login) Logout(c *gin.Context) {
	u := service.AllService.UserService.CurUser(c)
	if token, ok := c.Get("token"); ok {
		if tok, ok := token.(string); ok && tok != "" {
			service.AllService.UserService.Logout(u, tok)
		}
	}
	response.Success(c, nil)
}

// LoginOptions
// @Tags 登录
// @Summary 登录选项
// @Description 登录选项
// @Accept  json
// @Produce  json
// @Success 200 {object} []string
// @Failure 500 {object} response.ErrorResponse
// @Router /admin/login-options [post]
func (ct *Login) LoginOptions(c *gin.Context) {
	loginLimiter := global.LoginLimiter
	clientIp := c.ClientIP()
	banned, needCaptcha := loginLimiter.CheckSecurityStatus(clientIp)
	if banned {
		response.Fail(c, 101, response.TranslateMsg(c, "LoginBanned"))
		return
	}
	ops := service.AllService.OauthService.GetOauthProviders()
	response.Success(c, gin.H{
		"ops":          ops,
		"register":     global.Config.App.Register,
		"need_captcha": needCaptcha,
		"disable_pwd":  global.Config.App.DisablePwdLogin,
		"auto_oidc":    global.Config.App.DisablePwdLogin && len(ops) == 1,
	})
}

// OidcAuth
// @Tags Oauth
// @Summary OidcAuth
// @Description OidcAuth
// @Accept  json
// @Produce  json
// @Router /admin/oidc/auth [post]
func (ct *Login) OidcAuth(c *gin.Context) {
	// o := &api.Oauth{}
	// o.OidcAuth(c)
	f := &apiReq.OidcAuthRequest{}
	err := c.ShouldBindJSON(f)
	if err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	// 未认证入口: 限制进入 OAuth 缓存的字段长度
	if len(f.Op) > 32 || len(f.Id) > 64 || len(f.Uuid) > 128 ||
		len(f.DeviceInfo.Type) > 32 || len(f.DeviceInfo.Name) > 255 || len(f.DeviceInfo.Os) > 64 {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError"))
		return
	}

	err, state, verifier, nonce, url := service.AllService.OauthService.BeginAuth(f.Op)
	if err != nil {
		response.Error(c, response.TranslateMsg(c, err.Error()))
		return
	}

	loginToken := utils.RandomString(32)
	service.AllService.OauthService.SetOauthCache(state, &service.OauthCacheItem{
		Action:     service.OauthActionTypeLogin,
		Op:         f.Op,
		Id:         f.Id,
		DeviceType: "webadmin",
		// DeviceOs: ct.Platform(c),
		DeviceOs:   f.DeviceInfo.Os,
		Uuid:       f.Uuid,
		Verifier:   verifier,
		Nonce:      nonce,
		LoginToken: loginToken,
	}, 5*60)
	// 把 state 绑定到发起登录的浏览器, /auth-query 必须带回同一 cookie
	service.SetOauthBindCookie(c, loginToken, 5*60)

	response.Success(c, gin.H{
		"code": state,
		"url":  url,
	})
}

// OidcAuthQuery
// @Tags Oauth
// @Summary OidcAuthQuery
// @Description OidcAuthQuery
// @Accept  json
// @Produce  json
// @Success 200 {object} response.Response{data=adResp.LoginPayload}
// @Failure 500 {object} response.Response
// @Router /admin/oidc/auth-query [get]
func (ct *Login) OidcAuthQuery(c *gin.Context) {
	o := &api.Oauth{}
	u, ut, token := o.OidcAuthQueryPre(c)
	if u == nil || ut == nil {
		return
	}
	responseLoginSuccess(c, u, token)
}

func responseLoginSuccess(c *gin.Context, u *model.User, token string) {
	lp := &adResp.LoginPayload{}
	lp.FromUser(u)
	lp.Token = token
	lp.RouteNames = service.AllService.UserService.RouteNames(u)
	lp.IsAdmin = service.AllService.UserService.IsAdmin(u)
	lp.ServerId = u.ServerId
	lp.IsSuperAdmin = service.AllService.ServerService.IsSuperAdmin(u)
	response.Success(c, lp)
}
