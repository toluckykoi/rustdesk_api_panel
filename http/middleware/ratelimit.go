package middleware

import (
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/http/response"
)

// rateBucket 单个 IP 的令牌桶
type rateBucket struct {
	tokens   float64
	lastTime time.Time
}

// RateLimiter 基于 IP 的令牌桶限流, 用于协议性的未认证/低敏感接口,
// 防止伪造数据灌库(存储 DoS)与接口滥用
type RateLimiter struct {
	mu      sync.Mutex
	rate    float64 // 每秒补充令牌数
	burst   float64 // 桶容量
	buckets map[string]*rateBucket
	stop    chan struct{}
}

// NewRateLimiter perMinute 为每分钟允许的请求数
func NewRateLimiter(perMinute int) *RateLimiter {
	rl := &RateLimiter{
		rate:    float64(perMinute) / 60.0,
		burst:   float64(perMinute),
		buckets: make(map[string]*rateBucket),
		stop:    make(chan struct{}),
	}
	go rl.cleanup()
	return rl
}

// Allow 判断该 IP 是否允许通过
func (rl *RateLimiter) Allow(ip string) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	now := time.Now()
	b, ok := rl.buckets[ip]
	if !ok {
		rl.buckets[ip] = &rateBucket{tokens: rl.burst - 1, lastTime: now}
		return true
	}
	// 按经过时间补充令牌
	elapsed := now.Sub(b.lastTime).Seconds()
	b.tokens += elapsed * rl.rate
	if b.tokens > rl.burst {
		b.tokens = rl.burst
	}
	b.lastTime = now
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

// cleanup 定期清理长期不活跃的桶, 防止 map 无限增长
func (rl *RateLimiter) cleanup() {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			rl.mu.Lock()
			for ip, b := range rl.buckets {
				if time.Since(b.lastTime) > 10*time.Minute {
					delete(rl.buckets, ip)
				}
			}
			rl.mu.Unlock()
		case <-rl.stop:
			return
		}
	}
}

// IPRateLimit 返回按 ClientIP 限流的中间件, perMinute 为每分钟允许的请求数
// 注意: 每次调用会创建独立的限流器实例, 同一组接口应复用同一个实例
func IPRateLimit(perMinute int) gin.HandlerFunc {
	rl := NewRateLimiter(perMinute)
	return func(c *gin.Context) {
		if !rl.Allow(c.ClientIP()) {
			// 必须 Abort, 否则 gin 会继续执行后续 handler, 限流形同虚设
			c.Abort()
			response.Fail(c, http.StatusTooManyRequests, response.TranslateMsg(c, "TooManyRequests"))
			return
		}
		c.Next()
	}
}
