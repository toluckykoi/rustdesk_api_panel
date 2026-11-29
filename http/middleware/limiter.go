package middleware

import (
	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/global"
	"github.com/lejianwen/rustdesk-api/v2/http/response"
	"net/http"
)

func Limiter() gin.HandlerFunc {
	return func(c *gin.Context) {
		// 仅对认证入口执行 IP 封禁, 避免攻击者用少量失败登录把整个 NAT 出口
		// (办公网/运营商 CGNAT) 的所有 API 请求一起锁死
		switch c.Request.URL.Path {
		case "/api/login", "/api/admin/login", "/api/admin/user/register":
		default:
			c.Next()
			return
		}
		loginLimiter := global.LoginLimiter
		clientIp := c.ClientIP()
		banned, _ := loginLimiter.CheckSecurityStatus(clientIp)
		if banned {
			response.Fail(c, http.StatusLocked, response.TranslateMsg(c, "Banned"))
			c.Abort()
			return
		}
		c.Next()
	}
}
