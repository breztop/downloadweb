package main

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog"
)

const ClientIPKey = "client_ip"

func (a *App) realIPMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		header := a.Config().Server.TrustedProxyHeader
		ip := c.GetHeader(header)
		if ip == "" {
			ip = c.RemoteIP()
		}
		c.Set(ClientIPKey, ip)
		c.Next()
	}
}

func (a *App) structuredLogger() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()

		status := c.Writer.Status()
		duration := time.Since(start)
		var event *zerolog.Event
		switch {
		case status >= 500:
			event = a.logger.Error()
		case status >= 400:
			event = a.logger.Warn()
		default:
			event = a.logger.Info()
		}

		event.
			Str("event", "http_request").
			Str("method", c.Request.Method).
			Str("path", c.Request.URL.Path).
			Int("status", status).
			Dur("duration", duration).
			Str("ip", c.GetString(ClientIPKey)).
			Msg("")
	}
}

func (a *App) questionRateLimitMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		limiter := a.runtimeSnapshot().questionLimiter
		ip := c.GetString(ClientIPKey)
		allowed, remaining, resetAt := limiter.Allow(ip)
		if !allowed {
			retryAfter := limiter.RetryAfter(ip)
			a.logger.Warn().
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
				"message":     "too many requests",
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

func (a *App) downloadRateLimitMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		limiter := a.runtimeSnapshot().downloadLimiter
		ip := c.GetString(ClientIPKey)
		allowed, _, resetAt := limiter.Allow(ip)
		if !allowed {
			retryAfter := limiter.RetryAfter(ip)
			a.logger.Warn().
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
				"message":     "download rate limited",
				"retry_after": retryAfter,
			})
			return
		}
		c.Next()
	}
}
