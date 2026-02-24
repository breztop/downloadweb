package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog"
)

// ─────────────────────────────────────────────
// 全局变量
// ─────────────────────────────────────────────

var (
	globalConfig             Config
	globalConfigMu           sync.RWMutex
	globalQuestionBank       *QuestionBank
	globalDownloadStore      *DownloadTokenStore
	globalQuestionLimiter    *SlidingWindowLimiter
	globalDownloadLimiter    *SlidingWindowLimiter
	globalWrongAnswerLimiter *SlidingWindowLimiter
	appLogger                zerolog.Logger
)

// getCfg 线程安全地读取全局配置
func getCfg() Config {
	globalConfigMu.RLock()
	defer globalConfigMu.RUnlock()
	return globalConfig
}

// reloadConfig 从磁盘重新加载 config.json 并原子地更新 globalConfig
func reloadConfig(path string) error {
	newCfg, err := LoadConfig(path)
	if err != nil {
		return err
	}
	globalConfigMu.Lock()
	globalConfig = newCfg
	globalConfigMu.Unlock()
	return nil
}

func main() {
	// 初始化日志（JSON 格式，UTC 时间）
	zerolog.TimeFieldFormat = time.RFC3339
	appLogger = zerolog.New(os.Stdout).With().Timestamp().Logger()

	// 加载配置
	cfg, err := LoadConfig("./config.json")
	if err != nil {
		appLogger.Fatal().Err(err).Msg("failed to load config")
	}
	globalConfig = cfg

	// 创建必要目录
	for _, dir := range []string{cfg.FilesDir, cfg.PicDir, cfg.Question.QuestionDir} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			appLogger.Fatal().Err(err).Str("dir", dir).Msg("failed to create directory")
		}
	}

	// 初始化题库
	globalQuestionBank = NewQuestionBank(cfg.PicDir)
	if err := globalQuestionBank.Load(cfg.Question.QuestionDir); err != nil {
		appLogger.Fatal().Err(err).Msg("failed to load question bank")
	}

	// 初始化下载令牌存储
	globalDownloadStore = NewDownloadTokenStore(cfg.DownloadToken.ExpiresSeconds)

	// 初始化限速器
	globalQuestionLimiter = NewSlidingWindowLimiter(
		cfg.RateLimit.QuestionRequests.Max,
		time.Duration(cfg.RateLimit.QuestionRequests.WindowSeconds)*time.Second,
	)
	globalDownloadLimiter = NewSlidingWindowLimiter(
		cfg.RateLimit.DownloadRequests.Max,
		time.Duration(cfg.RateLimit.DownloadRequests.WindowSeconds)*time.Second,
	)
	globalWrongAnswerLimiter = NewSlidingWindowLimiter(
		cfg.RateLimit.WrongAnswer.Max,
		time.Duration(cfg.RateLimit.WrongAnswer.WindowSeconds)*time.Second,
	)

	// 设置 Gin
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(RealIPMiddleware(cfg.Server.TrustedProxyHeader))
	r.Use(StructuredLogger())

	// 静态文件服务
	r.Static("/css", cfg.FrontDir+"/css")
	r.Static("/js", cfg.FrontDir+"/js")
	r.StaticFile("/", cfg.FrontDir+"/index.html")

	// 题目图片静态服务（独立 handler，做穿越校验）
	r.GET("/question_pic/:filename", handleQuestionPic)

	// 应用下载子页面（所有 /dl/:slug 均返回同一 SPA 页面，由 JS 根据 slug 渲染）
	r.GET("/dl/:slug", func(c *gin.Context) {
		c.File(cfg.FrontDir + "/dl/index.html")
	})

	// API 路由
	api := r.Group("/api")
	{
		api.GET("/apps", handleGetApps)
		api.GET("/apps/:slug", handleGetApp)
		api.GET("/question",
			QuestionRateLimitMiddleware(globalQuestionLimiter),
			handleGetQuestion,
		)
		api.POST("/verify", handleVerify)
		api.GET("/files", handleListFiles)
		api.POST("/admin/reload", handleAdminReload)
	}

	// 下载路由（支持子目录路径，如 /download/cardchess/cardchess.apk）
	r.GET("/download/*filepath",
		DownloadRateLimitMiddleware(globalDownloadLimiter),
		handleDownload,
	)

	// 启动服务器
	srv := &http.Server{
		Addr:    fmt.Sprintf(":%d", cfg.Server.Port),
		Handler: r,
	}

	// 监听 SIGHUP 热重载题库，SIGINT/SIGTERM 优雅退出
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGHUP, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		appLogger.Info().Int("port", cfg.Server.Port).Msg("server starting")
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			appLogger.Fatal().Err(err).Msg("server error")
		}
	}()

	for sig := range sigCh {
		switch sig {
		case syscall.SIGHUP:
			appLogger.Info().Msg("SIGHUP received, reloading config and question bank")
			if err := reloadConfig("./config.json"); err != nil {
				appLogger.Error().Err(err).Msg("failed to reload config")
			} else {
				newCfg := getCfg()
				if err := globalQuestionBank.Load(newCfg.Question.QuestionDir); err != nil {
					appLogger.Error().Err(err).Msg("failed to reload question bank")
				} else {
					appLogger.Info().Int("apps_count", len(newCfg.Apps)).Msg("config reloaded")
				}
			}
		case syscall.SIGINT, syscall.SIGTERM:
			appLogger.Info().Msg("shutting down...")
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if err := srv.Shutdown(ctx); err != nil {
				appLogger.Error().Err(err).Msg("graceful shutdown failed")
			}
			return
		}
	}
}

// ─────────────────────────────────────────────
// POST /api/admin/reload — 热重载配置（无需重启进程）
// Header: Authorization: Bearer <admin_token>
// ─────────────────────────────────────────────

func handleAdminReload(c *gin.Context) {
	adminToken := getCfg().AdminToken
	if adminToken == "" {
		c.JSON(http.StatusForbidden, gin.H{
			"error":   "disabled",
			"message": "未配置 admin_token，热重载接口已禁用",
		})
		return
	}
	if c.GetHeader("Authorization") != "Bearer "+adminToken {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error":   "unauthorized",
			"message": "admin_token 无效",
		})
		return
	}
	if err := reloadConfig("./config.json"); err != nil {
		appLogger.Error().Err(err).Msg("admin reload config failed")
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "reload_failed",
			"message": err.Error(),
		})
		return
	}
	newCfg := getCfg()
	if err := globalQuestionBank.Load(newCfg.Question.QuestionDir); err != nil {
		appLogger.Warn().Err(err).Msg("admin reload question bank failed")
		c.JSON(http.StatusOK, gin.H{
			"message":    "config reloaded, question bank reload failed",
			"apps_count": len(newCfg.Apps),
		})
		return
	}
	appLogger.Info().
		Str("event", "admin_reload").
		Int("apps_count", len(newCfg.Apps)).
		Msg("config and question bank reloaded via API")
	c.JSON(http.StatusOK, gin.H{
		"message":    "ok",
		"apps_count": len(newCfg.Apps),
	})
}
