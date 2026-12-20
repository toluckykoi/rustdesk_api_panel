package web

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/global"
	"github.com/lejianwen/rustdesk-api/v2/service"
)

type Index struct {
}

func (i *Index) Index(c *gin.Context) {
	c.Redirect(302, "/_admin/")
}

// jsEscape JS 字符串字面量转义, 防止配置值中特殊字符破坏 JS 上下文(XSS)
func jsEscape(s string) string {
	r := strings.NewReplacer(
		`\`, `\\`,
		`'`, `\'`,
		`"`, `\"`,
		"\n", `\n`,
		"\r", `\r`,
		"<", `\x3c`,
		">", `\x3e`,
		"&", `\x26`,
	)
	return r.Replace(s)
}

func (i *Index) ConfigJs(c *gin.Context) {
	srvSvc := service.AllService.ServerService
	srv := srvSvc.CurServer(c)
	apiServer := srv.ApiServer
	if _, explicit := srvSvc.ExplicitServer(c); explicit && strings.TrimSpace(apiServer) == "" {
		// 显式服务端且未单独配置 ApiServer 时, 默认指向当前面板的该服务端入口
		scheme := "http"
		if c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https") {
			scheme = "https"
		}
		apiServer = scheme + "://" + c.Request.Host + "/s/" + srv.Code
	}
	if strings.TrimSpace(apiServer) == "" {
		apiServer = global.Config.Rustdesk.ApiServer
	}
	wsHost := srv.WsHost
	if wsHost == "" {
		// 服务端未单独配置 ws_host 时回退到全局配置
		wsHost = global.Config.Rustdesk.WsHost
	}
	apiServer = jsEscape(apiServer)
	wsHost = jsEscape(wsHost)
	magicQueryonline := srv.WebclientMagicQueryonline
	tmp := fmt.Sprintf(`localStorage.setItem('api-server', '%v');
const ws2_prefix = 'wc-';
localStorage.setItem(ws2_prefix+'api-server', '%v');

window.webclient_magic_queryonline = %d;
window.ws_host = '%v';
`, apiServer, apiServer, magicQueryonline, wsHost)

	c.Header("Content-Type", "application/javascript")
	c.Header("X-Content-Type-Options", "nosniff")
	c.String(200, tmp)
}

// WebClientStatic 多服务端 WebClient 静态资源: /s/:code/webclient/*
// 入口 HTML 中的配置脚本改写到当前服务端前缀, 使 WebClient 的登录与配置请求落在 /s/:code/api 下
func (i *Index) WebClientStatic(c *gin.Context) {
	base := filepath.Join(global.Config.Gin.ResourcesPath, "web")
	fp := c.Param("filepath")
	if fp == "" || fp == "/" || fp == "/index.html" {
		b, err := os.ReadFile(filepath.Join(base, "index.html"))
		if err != nil {
			c.Status(http.StatusNotFound)
			return
		}
		code := c.Param("code")
		html := strings.Replace(string(b),
			`<script src="/webclient-config/index.js"></script>`,
			`<script src="/s/`+code+`/webclient-config/index.js"></script>`, 1)
		c.Header("Cache-Control", "no-cache")
		c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(html))
		return
	}
	fs := http.StripPrefix("/s/"+c.Param("code")+"/webclient", http.FileServer(http.Dir(base)))
	fs.ServeHTTP(c.Writer, c.Request)
}
