package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func newSecurityHeadersEngine() *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(SecurityHeaders())
	r.GET("/", func(c *gin.Context) {
		c.String(http.StatusOK, "ok")
	})
	return r
}

func doSecurityHeadersRequest() *httptest.ResponseRecorder {
	r := newSecurityHeadersEngine()
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	r.ServeHTTP(w, req)
	return w
}

func assertCommonSecurityHeaders(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	if got := w.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q, want nosniff", got)
	}
	if got := w.Header().Get("Referrer-Policy"); got != "same-origin" {
		t.Errorf("Referrer-Policy = %q, want same-origin", got)
	}
	if got := w.Header().Get("Permissions-Policy"); got != "geolocation=(), microphone=(), camera=()" {
		t.Errorf("Permissions-Policy = %q", got)
	}
}

func TestSecurityHeaders_IframeDisabledByDefault(t *testing.T) {
	t.Setenv(EnvAllowIframe, "")
	t.Setenv(EnvIframeAncestors, "")

	w := doSecurityHeadersRequest()
	if got := w.Header().Get("X-Frame-Options"); got != "DENY" {
		t.Errorf("X-Frame-Options = %q, want DENY", got)
	}
	if got := w.Header().Get("Content-Security-Policy"); got != "" {
		t.Errorf("Content-Security-Policy = %q, want empty", got)
	}
	assertCommonSecurityHeaders(t, w)
}

func TestSecurityHeaders_IframeSwitchOffValues(t *testing.T) {
	for _, v := range []string{"0", "false", "no", "off", "anything"} {
		t.Run("value="+v, func(t *testing.T) {
			t.Setenv(EnvAllowIframe, v)
			w := doSecurityHeadersRequest()
			if got := w.Header().Get("X-Frame-Options"); got != "DENY" {
				t.Errorf("X-Frame-Options = %q, want DENY", got)
			}
			if got := w.Header().Get("Content-Security-Policy"); got != "" {
				t.Errorf("Content-Security-Policy = %q, want empty", got)
			}
		})
	}
}

func TestSecurityHeaders_IframeEnabledDefaultAncestors(t *testing.T) {
	for _, v := range []string{"1", "true", "TRUE", "yes", "on"} {
		t.Run("value="+v, func(t *testing.T) {
			t.Setenv(EnvAllowIframe, v)
			t.Setenv(EnvIframeAncestors, "")

			w := doSecurityHeadersRequest()
			if got := w.Header().Get("X-Frame-Options"); got != "" {
				t.Errorf("X-Frame-Options = %q, want empty", got)
			}
			if got := w.Header().Get("Content-Security-Policy"); got != "frame-ancestors *" {
				t.Errorf("Content-Security-Policy = %q, want frame-ancestors *", got)
			}
			assertCommonSecurityHeaders(t, w)
		})
	}
}

func TestSecurityHeaders_IframeEnabledCustomAncestors(t *testing.T) {
	t.Setenv(EnvAllowIframe, "1")
	t.Setenv(EnvIframeAncestors, " 'self' http://192.168.120.197:5666 ")

	w := doSecurityHeadersRequest()
	if got := w.Header().Get("X-Frame-Options"); got != "" {
		t.Errorf("X-Frame-Options = %q, want empty", got)
	}
	if got := w.Header().Get("Content-Security-Policy"); got != "frame-ancestors 'self' http://192.168.120.197:5666" {
		t.Errorf("Content-Security-Policy = %q", got)
	}
	assertCommonSecurityHeaders(t, w)
}

func TestEnvTruthy(t *testing.T) {
	for _, v := range []string{"1", "true", "TRUE", "Yes", "on", " on "} {
		if !envTruthy(v) {
			t.Errorf("envTruthy(%q) = false, want true", v)
		}
	}
	for _, v := range []string{"", "0", "false", "no", "off", "2"} {
		if envTruthy(v) {
			t.Errorf("envTruthy(%q) = true, want false", v)
		}
	}
}
