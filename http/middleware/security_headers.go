package middleware

import (
	"os"
	"strings"

	"github.com/gin-gonic/gin"
)

const (
	// EnvAllowIframe 为 "1"/"true"/"yes"/"on" 时允许页面被 iframe 嵌入，默认关闭。
	// 开启后移除 X-Frame-Options: DENY，改用 CSP frame-ancestors 限制可嵌入来源；
	// 未开启时保持原有的 X-Frame-Options: DENY 安全姿态。
	EnvAllowIframe = "RUSTDESK_API_ALLOW_IFRAME"
	// EnvIframeAncestors 可选，指定 CSP frame-ancestors 允许的来源（如 "'self' https://nas.example.com"），
	// 未设置时默认 "*"（仅在 EnvAllowIframe 开启时生效）。
	EnvIframeAncestors = "RUSTDESK_API_IFRAME_ANCESTORS"
)

// SecurityHeaders 设置基础安全响应头, 降低点击劫持/MIME 嗅探风险
func SecurityHeaders() gin.HandlerFunc {
	allowIframe := envTruthy(os.Getenv(EnvAllowIframe))
	ancestors := strings.TrimSpace(os.Getenv(EnvIframeAncestors))
	if ancestors == "" {
		ancestors = "*"
	}

	return func(c *gin.Context) {
		h := c.Writer.Header()
		if allowIframe {
			// 需要被 iframe 嵌入的场景（如 fnOS 桌面入口）: X-Frame-Options 会覆盖 CSP 策略,
			// 因此移除 XFO, 用 frame-ancestors 显式声明允许的来源。
			h.Set("Content-Security-Policy", "frame-ancestors "+ancestors)
		} else {
			h.Set("X-Frame-Options", "DENY")
		}
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Permissions-Policy", "geolocation=(), microphone=(), camera=()")
		c.Next()
	}
}

// envTruthy 解析布尔型环境变量, 仅明确开启值返回 true, 其余（含空值）均视为关闭
func envTruthy(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}
