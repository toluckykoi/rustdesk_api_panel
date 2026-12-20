package admin

import (
	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/http/response"
	"github.com/lejianwen/rustdesk-api/v2/service"
	"gorm.io/gorm"
)

// scopeUserWhere 按当前管理员可见的服务端范围过滤以 user_id 归属的数据表
// (地址簿、标签、集合、分享规则等表没有 server_id 列, 通过所属用户归属判定)
func scopeUserWhere(c *gin.Context, tx *gorm.DB, column string) *gorm.DB {
	sid, all := service.AllService.ServerService.Scope(c)
	if all {
		return tx
	}
	return tx.Where(column+" in (select id from users where server_id = ?)", sid)
}

// userInScope 目标用户是否在当前管理员可见服务端范围内
func userInScope(c *gin.Context, userId uint) bool {
	return service.AllService.ServerService.UserInScope(c, userId)
}

// requireSuperAdmin 仅全局超级管理员可执行的操作(全局分组/OAuth 提供商等)
func requireSuperAdmin(c *gin.Context) bool {
	cur := service.AllService.UserService.CurUser(c)
	if !service.AllService.ServerService.IsSuperAdmin(cur) {
		response.Fail(c, 403, response.TranslateMsg(c, "NoAccess"))
		return false
	}
	return true
}
