package middleware

import (
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// bucket 单键的令牌桶
type bucket struct {
	tokens   float64
	lastSeen time.Time
}

// RateLimiter 基于令牌桶的进程内限流器
type RateLimiter struct {
	mu       sync.Mutex
	buckets  map[string]*bucket
	rate     float64 // 每秒补充的令牌数
	capacity float64 // 桶容量（允许的突发量）
	lastGC   time.Time
}

// NewRateLimiter 创建限流器，perMinute 为每分钟允许的请求数，<=0 表示不限制
func NewRateLimiter(perMinute int) *RateLimiter {
	if perMinute <= 0 {
		return nil
	}
	limiter := &RateLimiter{
		buckets:  make(map[string]*bucket),
		rate:     float64(perMinute) / 60.0,
		capacity: float64(perMinute),
		lastGC:   time.Now(),
	}
	// 突发量至少允许 20 个请求，避免正常页面加载被误伤
	if limiter.capacity < 20 {
		limiter.capacity = 20
	}
	return limiter
}

// Allow 判断某个键是否允许通过
func (l *RateLimiter) Allow(key string) bool {
	if l == nil {
		return true
	}

	now := time.Now()

	l.mu.Lock()
	defer l.mu.Unlock()

	l.gcLocked(now)

	b, exists := l.buckets[key]
	if !exists {
		l.buckets[key] = &bucket{tokens: l.capacity - 1, lastSeen: now}
		return true
	}

	elapsed := now.Sub(b.lastSeen).Seconds()
	b.tokens += elapsed * l.rate
	if b.tokens > l.capacity {
		b.tokens = l.capacity
	}
	b.lastSeen = now

	if b.tokens < 1 {
		return false
	}

	b.tokens--
	return true
}

// 定期清理长时间不活跃的键，避免内存无限增长
func (l *RateLimiter) gcLocked(now time.Time) {
	if now.Sub(l.lastGC) < 5*time.Minute {
		return
	}
	l.lastGC = now
	for key, b := range l.buckets {
		if now.Sub(b.lastSeen) > 10*time.Minute {
			delete(l.buckets, key)
		}
	}
}

// RateLimit 返回全局限流中间件
func RateLimit(perMinute int) gin.HandlerFunc {
	limiter := NewRateLimiter(perMinute)
	return func(c *gin.Context) {
		if limiter == nil {
			c.Next()
			return
		}

		key := c.ClientIP()
		if user := GetCurrentUser(c); user != nil {
			key = "user:" + strconv.FormatUint(uint64(user.ID), 10)
		}

		if !limiter.Allow(key) {
			c.Header("Retry-After", "30")
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
				"error": "请求过于频繁，请稍后再试",
			})
			return
		}

		c.Next()
	}
}
