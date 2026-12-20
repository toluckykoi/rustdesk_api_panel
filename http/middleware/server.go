package middleware

import (
	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/service"
)

// ResolveServer 解析 /s/:code/ 路径中的服务端标识, 将命中的服务端写入上下文
// 未携带 code 的请求(默认 /api) 交由后续逻辑按用户所属服务端/默认服务端处理
func ResolveServer() gin.HandlerFunc {
	return func(c *gin.Context) {
		code := c.Param("code")
		if code == "" {
			c.Next()
			return
		}
		s := service.AllService.ServerService.InfoByCode(code)
		if s.Id == 0 || s.Status != model.COMMON_STATUS_ENABLE {
			c.JSON(404, gin.H{
				"error": "ServerNotFound",
			})
			c.Abort()
			return
		}
		c.Set(service.CtxCurServerKey, s)
		c.Set(service.CtxExplicitSrv, true)
		c.Next()
	}
}

// CheckUserServer 校验已登录用户是否有权访问显式指定的服务端
// 全局超级管理员可访问全部服务端, 其余账号仅能访问所属服务端
func CheckUserServer(c *gin.Context, user *model.User) bool {
	svc := service.AllService.ServerService
	srv, explicit := svc.ExplicitServer(c)
	if !explicit {
		return true
	}
	if svc.IsSuperAdmin(user) {
		return true
	}
	return svc.UserServerId(user) == srv.Id
}
