package router

import (
	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/global"
	"github.com/lejianwen/rustdesk-api/v2/http/controller/web"
	"net/http"
)

func WebInit(g *gin.Engine) {
	i := &web.Index{}
	g.GET("/", i.Index)

	if global.Config.App.WebClient == 1 {
		g.GET("/webclient-config/index.js", i.ConfigJs)
	}

	if global.Config.App.WebClient == 1 {
		g.StaticFS("/webclient", http.Dir(global.Config.Gin.ResourcesPath+"/web"))
		g.StaticFS("/webclient2", http.Dir(global.Config.Gin.ResourcesPath+"/web2"))
	}
	// 管理端为打包后的前端资源, 更新时文件名不变; 强制浏览器每次校验(304),
	// 避免模块被启发式缓存导致更新后加载到旧脚本
	adminFS := http.StripPrefix("/_admin/", http.FileServer(http.Dir(global.Config.Gin.ResourcesPath+"/admin")))
	adminHandler := func(c *gin.Context) {
		c.Header("Cache-Control", "no-cache")
		adminFS.ServeHTTP(c.Writer, c.Request)
	}
	g.GET("/_admin/*filepath", adminHandler)
	g.HEAD("/_admin/*filepath", adminHandler)
	g.GET("/_admin", func(c *gin.Context) {
		c.Header("Cache-Control", "no-cache")
		http.Redirect(c.Writer, c.Request, "/_admin/", http.StatusMovedPermanently)
	})
}
