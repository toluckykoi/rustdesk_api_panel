package middleware

import (
	"strings"

	"github.com/gin-gonic/gin"
)

// WebClientNoCache 为 webclient 静态资源设置协商缓存(no-cache):
// 这些文件不带内容哈希, 若被浏览器强缓存, 面板升级后会继续运行旧的 main.dart.js。
func WebClientNoCache() gin.HandlerFunc {
	return func(c *gin.Context) {
		p := c.Request.URL.Path
		if strings.HasPrefix(p, "/webclient") ||
			(strings.HasPrefix(p, "/s/") && strings.Contains(p, "/webclient")) {
			c.Header("Cache-Control", "no-cache")
		}
		c.Next()
	}
}
