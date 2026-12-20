package api

import (
	"encoding/json"
	"fmt"
	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/global"
	"github.com/lejianwen/rustdesk-api/v2/http/request/api"
	"github.com/lejianwen/rustdesk-api/v2/http/response"
	apiResp "github.com/lejianwen/rustdesk-api/v2/http/response/api"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/service"
	"net/http"
)

type Login struct {
}

// Login 登录
// @Tags 登录
// @Summary 登录
// @Description 登录
// @Accept  json
// @Produce  json
// @Param body body api.LoginForm true "登录表单"
// @Success 200 {object} apiResp.LoginRes
// @Failure 500 {object} response.ErrorResponse
// @Router /login [post]
func (l *Login) Login(c *gin.Context) {
	if global.Config.App.DisablePwdLogin {
		response.Error(c, response.TranslateMsg(c, "PwdLoginDisabled"))
		return
	}

	// 检查登录限制
	loginLimiter := global.LoginLimiter
	clientIp := c.ClientIP()

	f := &api.LoginForm{}
	err := c.ShouldBindJSON(f)
	//fmt.Println(f)
	if err != nil {
		loginLimiter.RecordFailedLogin(clientIp, f.Username)
		global.Logger.Warn(fmt.Sprintf("Login Fail: %s %s %s", "ParamsError", c.RemoteIP(), c.ClientIP()))
		response.Error(c, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	// 未认证入口: 限制用户名/密码长度, 防止超长输入进入限流键/数据库查询
	if len(f.Username) > 255 || len(f.Password) > 1024 ||
		len(f.Captcha) > 64 || len(f.CaptchaId) > 128 {
		loginLimiter.RecordFailedLogin(clientIp, f.Username)
		response.Error(c, response.TranslateMsg(c, "ParamsError"))
		return
	}
	// 设备信息会写入 login_logs/peer 绑定, 同样限制长度
	if len(f.Id) > 64 || len(f.Uuid) > 128 || len(f.DeviceInfo.Type) > 32 ||
		len(f.DeviceInfo.Os) > 64 || len(f.DeviceInfo.Name) > 255 {
		loginLimiter.RecordFailedLogin(clientIp, f.Username)
		response.Error(c, response.TranslateMsg(c, "ParamsError"))
		return
	}

	errList := global.Validator.ValidStruct(c, f)
	if len(errList) > 0 {
		loginLimiter.RecordFailedLogin(clientIp, f.Username)
		global.Logger.Warn(fmt.Sprintf("Login Fail: %s %s %s", "ParamsError", c.RemoteIP(), c.ClientIP()))
		response.Error(c, errList[0])
		return
	}

	// 同时评估 IP 与用户名两个维度的失败次数, 达到阈值后强制验证码
	banned, _ := loginLimiter.LoginSecurityStatus(clientIp, f.Username)
	if banned {
		response.Error(c, response.TranslateMsg(c, "Banned"))
		return
	}
	// API 登录方(RustDesk 客户端)没有验证码交互能力, 不能像管理端那样强制要求验证码,
	// 否则同一 NAT 出口只要有 3 次失败, 所有用户都会被锁在登录页之外。
	// IP 维度的暴力破解防护仍由 BanThreshold(默认 5 次失败封禁 30 分钟)承担;
	// 若客户端主动提交了验证码字段(网页版 API), 则照常校验。
	if f.CaptchaId != "" || f.Captcha != "" {
		if f.CaptchaId == "" || f.Captcha == "" || !loginLimiter.VerifyCaptcha(f.CaptchaId, f.Captcha) {
			// 验证码失败同样计入失败次数, 防止无限次换验证码暴力尝试
			loginLimiter.RecordFailedLogin(clientIp, f.Username)
			response.Error(c, response.TranslateMsg(c, "CaptchaError"))
			return
		}
	}

	u := service.AllService.UserService.InfoByUsernamePassword(f.Username, f.Password)

	if u.Id == 0 {
		loginLimiter.RecordFailedLogin(clientIp, f.Username)
		global.Logger.Warn(fmt.Sprintf("Login Fail: %s %s %s", "UsernameOrPasswordError", c.RemoteIP(), c.ClientIP()))
		response.Error(c, response.TranslateMsg(c, "UsernameOrPasswordError"))
		return
	}

	if !service.AllService.UserService.CheckUserEnable(u) {
		// 禁用账号同样计入失败次数, 否则攻击者可无限猜测密码而不触发限流,
		// 一旦账号被重新启用即可用已猜中的密码登录。
		loginLimiter.RecordFailedLogin(clientIp, f.Username)
		response.Error(c, response.TranslateMsg(c, "UserDisabled"))
		return
	}
	if !service.AllService.ServerService.UserServerEnabled(u) {
		loginLimiter.RecordFailedLogin(clientIp, f.Username)
		response.Error(c, response.TranslateMsg(c, "ServerDisabled"))
		return
	}

	// 通过 /s/:code/api/login 指定服务端登录时, 账号必须属于该服务端(超级管理员除外),
	// 防止用一个服务端的账号在另一个服务端的入口登录并拿到该服务端的令牌。
	serverId := uint(0)
	if srv, explicit := service.AllService.ServerService.ExplicitServer(c); explicit {
		serverId = srv.Id
		if !service.AllService.ServerService.IsSuperAdmin(u) &&
			service.AllService.ServerService.UserServerId(u) != srv.Id {
			loginLimiter.RecordFailedLogin(clientIp, f.Username)
			response.Error(c, response.TranslateMsg(c, "UsernameOrPasswordError"))
			return
		}
	}

	//根据refer判断是webclient还是app
	ref := c.GetHeader("referer")
	if ref != "" {
		f.DeviceInfo.Type = model.LoginLogClientWeb
	}

	ut, token := service.AllService.UserService.Login(u, &model.LoginLog{
		UserId:   u.Id,
		ServerId: serverId,
		Client:   f.DeviceInfo.Type,
		DeviceId: f.Id,
		Uuid:     f.Uuid,
		Ip:       c.ClientIP(),
		Type:     model.LoginLogTypeAccount,
		Platform: f.DeviceInfo.Os,
	})

	if ut == nil {
		response.Error(c, response.TranslateMsg(c, "LoginFailed"))
		return
	}

	// 登录成功，清除登录限制
	loginLimiter.RemoveLoginAttempts(clientIp, f.Username)

	c.JSON(http.StatusOK, apiResp.LoginRes{
		AccessToken: token,
		Type:        "access_token",
		User:        *(&apiResp.UserPayload{}).FromUser(u),
	})
}

// LoginOptions
// @Tags 登录
// @Summary 登录选项
// @Description 登录选项
// @Accept  json
// @Produce  json
// @Success 200 {object} []string
// @Failure 500 {object} response.ErrorResponse
// @Router /login-options [get]
func (l *Login) LoginOptions(c *gin.Context) {
	ops := service.AllService.OauthService.GetOauthProviders()
	if global.Config.App.WebSso {
		ops = append(ops, model.OauthTypeWebauth)
	}
	var oidcItems []map[string]string
	for _, v := range ops {
		oidcItems = append(oidcItems, map[string]string{"name": v})
	}
	common, err := json.Marshal(oidcItems)
	if err != nil {
		response.Error(c, response.TranslateMsg(c, "SystemError")+err.Error())
		return
	}
	var res []string
	res = append(res, "common-oidc/"+string(common))
	for _, v := range ops {
		res = append(res, "oidc/"+v)
	}
	c.JSON(http.StatusOK, res)
}

// Logout
// @Tags 登录
// @Summary 登出
// @Description 登出
// @Accept  json
// @Produce  json
// @Success 200 {string} string
// @Failure 500 {object} response.ErrorResponse
// @Router /logout [post]
func (l *Login) Logout(c *gin.Context) {
	u := service.AllService.UserService.CurUser(c)
	if token, ok := c.Get("token"); ok {
		if tok, ok := token.(string); ok && tok != "" {
			service.AllService.UserService.Logout(u, tok)
		}
	}
	c.JSON(http.StatusOK, nil)

}
