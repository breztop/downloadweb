package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog"
)

type runtimeState struct {
	questionBank       *QuestionBank
	downloadStore      *DownloadTokenStore
	questionLimiter    *SlidingWindowLimiter
	downloadLimiter    *SlidingWindowLimiter
	wrongAnswerLimiter *SlidingWindowLimiter
}

func (r runtimeState) close() {
	if r.downloadStore != nil {
		r.downloadStore.Close()
	}
	if r.questionLimiter != nil {
		r.questionLimiter.Close()
	}
	if r.downloadLimiter != nil {
		r.downloadLimiter.Close()
	}
	if r.wrongAnswerLimiter != nil {
		r.wrongAnswerLimiter.Close()
	}
}

type App struct {
	logger     zerolog.Logger
	configPath string

	mu      sync.RWMutex
	cfg     Config
	runtime runtimeState
}

func NewApp(configPath string, logger zerolog.Logger) (*App, error) {
	app := &App{
		logger:     logger,
		configPath: configPath,
	}

	cfg, err := LoadConfig(configPath)
	if err != nil {
		return nil, err
	}
	if err := app.applyConfig(cfg); err != nil {
		return nil, err
	}
	return app, nil
}

func (a *App) Config() Config {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.cfg
}

func (a *App) runtimeSnapshot() runtimeState {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.runtime
}

func (a *App) applyConfig(cfg Config) error {
	for _, dir := range []string{cfg.FilesDir, cfg.PicDir, cfg.Question.QuestionDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create dir %s: %w", dir, err)
		}
	}

	questionBank := NewQuestionBank(cfg.PicDir, a.logger)
	if err := questionBank.Load(cfg.Question.QuestionDir); err != nil {
		return err
	}

	runtime := runtimeState{
		questionBank:       questionBank,
		downloadStore:      NewDownloadTokenStore(cfg.DownloadToken.ExpiresSeconds),
		questionLimiter:    NewSlidingWindowLimiter(cfg.RateLimit.QuestionRequests.Max, time.Duration(cfg.RateLimit.QuestionRequests.WindowSeconds)*time.Second),
		downloadLimiter:    NewSlidingWindowLimiter(cfg.RateLimit.DownloadRequests.Max, time.Duration(cfg.RateLimit.DownloadRequests.WindowSeconds)*time.Second),
		wrongAnswerLimiter: NewSlidingWindowLimiter(cfg.RateLimit.WrongAnswer.Max, time.Duration(cfg.RateLimit.WrongAnswer.WindowSeconds)*time.Second),
	}

	a.mu.Lock()
	oldRuntime := a.runtime
	a.cfg = cfg
	a.runtime = runtime
	a.mu.Unlock()

	oldRuntime.close()

	return nil
}

func (a *App) Reload() (Config, error) {
	cfg, err := LoadConfig(a.configPath)
	if err != nil {
		return Config{}, err
	}
	if err := a.applyConfig(cfg); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (a *App) Close() {
	a.mu.Lock()
	oldRuntime := a.runtime
	a.runtime = runtimeState{}
	a.mu.Unlock()
	oldRuntime.close()
}

func (a *App) Router() *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(a.realIPMiddleware())
	r.Use(a.structuredLogger())

	cfg := a.Config()
	r.Static("/css", filepath.Join(cfg.FrontDir, "css"))
	r.Static("/js", filepath.Join(cfg.FrontDir, "js"))
	r.StaticFile("/", filepath.Join(cfg.FrontDir, "index.html"))

	r.GET("/question_pic/:filename", a.handleQuestionPic)
	r.GET("/dl/:slug", func(c *gin.Context) {
		c.File(filepath.Join(a.Config().FrontDir, "dl", "index.html"))
	})

	api := r.Group("/api")
	{
		api.GET("/apps", a.handleGetApps)
		api.GET("/apps/:slug", a.handleGetApp)
		api.GET("/question", a.questionRateLimitMiddleware(), a.handleGetQuestion)
		api.POST("/verify", a.handleVerify)
		api.GET("/files", a.handleListFiles)
		api.POST("/admin/reload", a.handleAdminReload)
	}

	r.GET("/download/*filepath", a.downloadRateLimitMiddleware(), a.handleDownload)
	return r
}
