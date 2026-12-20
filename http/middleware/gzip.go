package middleware

import (
	"compress/gzip"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
)

var gzipWriterPool = sync.Pool{
	New: func() any {
		w, _ := gzip.NewWriterLevel(io.Discard, gzip.BestSpeed)
		return w
	},
}

// Gzip 对文本类响应启用 gzip 压缩, 降低 webclient 静态资源与管理端 API 的传输量
func Gzip() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !acceptsGzip(c.Request.Header.Get("Accept-Encoding")) ||
			c.Request.Method == http.MethodHead ||
			c.Request.Header.Get("Range") != "" ||
			strings.Contains(strings.ToLower(c.Request.Header.Get("Connection")), "upgrade") {
			c.Next()
			return
		}
		gz := &gzipWriter{ResponseWriter: c.Writer}
		c.Writer = gz
		c.Next()
		gz.finish()
	}
}

func acceptsGzip(header string) bool {
	for _, part := range strings.Split(header, ",") {
		segs := strings.SplitN(strings.TrimSpace(part), ";", 2)
		if !strings.EqualFold(strings.TrimSpace(segs[0]), "gzip") {
			continue
		}
		if len(segs) == 2 && strings.Contains(strings.ReplaceAll(segs[1], " ", ""), "q=0") &&
			!strings.Contains(strings.ReplaceAll(segs[1], " ", ""), "q=0.") {
			continue
		}
		return true
	}
	return false
}

func isCompressibleContentType(ct string) bool {
	ct = strings.ToLower(strings.TrimSpace(ct))
	if i := strings.IndexByte(ct, ';'); i >= 0 {
		ct = strings.TrimSpace(ct[:i])
	}
	if strings.HasPrefix(ct, "text/") {
		return true
	}
	switch ct {
	case "application/json",
		"application/javascript",
		"application/x-javascript",
		"application/xml",
		"application/xhtml+xml",
		"application/manifest+json",
		"image/svg+xml":
		return true
	}
	return false
}

type gzipWriter struct {
	gin.ResponseWriter
	gz          *gzip.Writer
	decided     bool
	compressing bool
}

func (w *gzipWriter) decide(code int) {
	if w.decided {
		return
	}
	w.decided = true
	if code != http.StatusOK {
		return
	}
	h := w.Header()
	if !isCompressibleContentType(h.Get("Content-Type")) {
		return
	}
	// 已知长度且很小(1KB 以下)的响应压缩不划算
	if cl := h.Get("Content-Length"); cl != "" {
		if n, err := strconv.Atoi(cl); err == nil && n < 1024 {
			return
		}
	}
	gz := gzipWriterPool.Get().(*gzip.Writer)
	gz.Reset(w.ResponseWriter)
	w.gz = gz
	w.compressing = true
	h.Set("Content-Encoding", "gzip")
	h.Add("Vary", "Accept-Encoding")
	h.Del("Content-Length")
	h.Del("Accept-Ranges")
}

func (w *gzipWriter) WriteHeader(code int) {
	w.decide(code)
	w.ResponseWriter.WriteHeader(code)
}

func (w *gzipWriter) Write(b []byte) (int, error) {
	if !w.decided {
		w.decide(http.StatusOK)
	}
	if w.compressing && w.gz != nil {
		return w.gz.Write(b)
	}
	return w.ResponseWriter.Write(b)
}

func (w *gzipWriter) WriteString(s string) (int, error) {
	return w.Write([]byte(s))
}

func (w *gzipWriter) Flush() {
	if w.gz != nil {
		_ = w.gz.Flush()
	}
	w.ResponseWriter.Flush()
}

func (w *gzipWriter) finish() {
	if w.gz != nil {
		_ = w.gz.Close()
		gzipWriterPool.Put(w.gz)
		w.gz = nil
	}
}
