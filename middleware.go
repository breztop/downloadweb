package main

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog"
)

// ClientIPKey gin context key
const ClientIPKey = "client_ip"

// RealIPMiddleware 从可信代理头部提取真实客户端 IP
func RealIPMiddleware(header string) gin.HandlerFunc {
	return func(c *gin.Context) {
		ip := c.GetHeader(header)
		if ip == "" {
			ip = c.RemoteIP()
		}
		c.Set(ClientIPKey, ip)
		c.Next()
	}
}

// StructuredLogger 结构化 JSON 日志中间件
func StructuredLogger() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		duration := time.Since(start)

		var event *zerolog.Event
		status := c.Writer.Status()
		if status >= 500 {
			event = appLogger.Error()
		} else if status >= 400 {
			event = appLogger.Warn()
		} else {
			event = appLogger.Info()
		}
		event.
			Str("event", "http_request").
			Str("method", c.Request.Method).
			Str("path", c.Request.URL.Path).
			Int("status", status).
			Dur("duration_ms", duration).
			Str("ip", c.GetString(ClientIPKey)).
			Msg("")
	}
}

// QuestionRateLimitMiddleware 对 GET /api/question 的限速
func QuestionRateLimitMiddleware(limiter *SlidingWindowLimiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		ip := c.GetString(ClientIPKey)
		allowed, remaining, resetAt := limiter.Allow(ip)
		if !allowed {
			retryAfter := limiter.RetryAfter(ip)
			appLogger.Warn().
				Str("event", "rate_limit_hit").
				Str("ip", ip).
				Str("path", c.Request.URL.Path).
				Msg("")
			c.Header("Retry-After", strconv.Itoa(retryAfter))
			c.Header("X-RateLimit-Limit", strconv.Itoa(limiter.max))
			c.Header("X-RateLimit-Remaining", "0")
			c.Header("X-RateLimit-Reset", strconv.FormatInt(resetAt.Unix(), 10))
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
				"error":       "rate_limit_exceeded",
				"message":     "请求过于频繁",
				"retry_after": retryAfter,
			})
			return
		}
		c.Header("X-RateLimit-Limit", strconv.Itoa(limiter.max))
		c.Header("X-RateLimit-Remaining", strconv.Itoa(remaining))
		c.Header("X-RateLimit-Reset", strconv.FormatInt(resetAt.Unix(), 10))
		c.Next()
	}
}

// DownloadRateLimitMiddleware 对 GET /download/:filename 的限速
func DownloadRateLimitMiddleware(limiter *SlidingWindowLimiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		ip := c.GetString(ClientIPKey)
		allowed, _, resetAt := limiter.Allow(ip)
		if !allowed {
			retryAfter := limiter.RetryAfter(ip)
			appLogger.Warn().
				Str("event", "rate_limit_hit").
				Str("ip", ip).
				Str("path", c.Request.URL.Path).
				Msg("")
			c.Header("Retry-After", strconv.Itoa(retryAfter))
			c.Header("X-RateLimit-Limit", strconv.Itoa(limiter.max))
			c.Header("X-RateLimit-Remaining", "0")
			c.Header("X-RateLimit-Reset", strconv.FormatInt(resetAt.Unix(), 10))
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
				"error":       "rate_limit_exceeded",
				"message":     "下载过于频繁，请稍后再试",
				"retry_after": retryAfter,
			})
			return
		}
		c.Next()
	}
}
