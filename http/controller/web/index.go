package web

import (
	"fmt"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/global"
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
	apiServer := jsEscape(global.Config.Rustdesk.ApiServer)
	wsHost := jsEscape(global.Config.Rustdesk.WsHost)
	magicQueryonline := global.Config.Rustdesk.WebclientMagicQueryonline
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
