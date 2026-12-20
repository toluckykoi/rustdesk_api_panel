package router

import (
	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/global"
	"github.com/lejianwen/rustdesk-api/v2/http/controller/web"
	"github.com/lejianwen/rustdesk-api/v2/http/middleware"
	"net/http"
)

func WebInit(g *gin.Engine) {
	i := &web.Index{}
	// webclient 静态资源不带内容哈希, 强制协商缓存避免升级后沿用旧脚本
	g.Use(middleware.WebClientNoCache())
	g.GET("/", i.Index)

	if global.Config.App.WebClient == 1 {
		g.GET("/webclient-config/index.js", i.ConfigJs)
		// 多服务端: 按服务端生成 WebClient 配置与 WebClient 入口
		g.GET("/s/:code/webclient-config/index.js", middleware.ResolveServer(), i.ConfigJs)
		g.GET("/s/:code/webclient/*filepath", middleware.ResolveServer(), i.WebClientStatic)
	}

	if global.Config.App.WebClient == 1 {
		g.StaticFS("/webclient", http.Dir(global.Config.Gin.ResourcesPath+"/web"))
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
