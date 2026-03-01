package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

func (a *App) handleGetApps(c *gin.Context) {
	cfg := a.Config()
	items := make([]AppListItem, 0, len(cfg.Apps))
	for _, appCfg := range cfg.Apps {
		keys := make([]string, 0, len(appCfg.Platforms))
		for k := range appCfg.Platforms {
			keys = append(keys, k)
		}
		items = append(items, AppListItem{
			Slug:      appCfg.Slug,
			Name:      appCfg.Name,
			Abbr:      appCfg.Abbr,
			Icon:      appCfg.Icon,
			Tagline:   appCfg.Tagline,
			Desc:      appCfg.Desc,
			Platforms: keys,
		})
	}
	c.JSON(http.StatusOK, gin.H{"apps": items})
}

func (a *App) handleGetApp(c *gin.Context) {
	cfg := a.Config()
	slug := c.Param("slug")
	for _, appCfg := range cfg.Apps {
		if appCfg.Slug != slug {
			continue
		}

		enriched := make(map[string]gin.H, len(appCfg.Platforms))
		for key, p := range appCfg.Platforms {
			sizeHuman := p.Size
			available := false
			if p.File != "" {
				if info, err := os.Stat(filepath.Join(cfg.FilesDir, p.File)); err == nil {
					available = true
					if sizeHuman == "" {
						sizeHuman = humanSize(info.Size())
					}
				}
			}
			enriched[key] = gin.H{
				"label":     p.Label,
				"cls":       p.Cls,
				"icon":      p.Icon,
				"file":      p.File,
				"ext":       p.Ext,
				"size":      sizeHuman,
				"version":   p.Version,
				"available": available,
			}
		}

		c.JSON(http.StatusOK, gin.H{
			"slug":      appCfg.Slug,
			"name":      appCfg.Name,
			"abbr":      appCfg.Abbr,
			"icon":      appCfg.Icon,
			"tagline":   appCfg.Tagline,
			"desc":      appCfg.Desc,
			"platforms": enriched,
		})
		return
	}
	c.JSON(http.StatusNotFound, gin.H{"error": "app_not_found", "message": "app not found"})
}

func (a *App) handleGetQuestion(c *gin.Context) {
	runtime := a.runtimeSnapshot()
	question := runtime.questionBank.Random()
	if question == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"error":   "no_questions",
			"message": "question bank unavailable",
		})
		return
	}

	cfg := a.Config()
	ip := c.GetString(ClientIPKey)
	questionToken, err := IssueQuestionToken(question, ip, cfg.Question.TimeoutSeconds, cfg.HMACSecret)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal_error"})
		return
	}

	picURL := ""
	if question.Pic != "" {
		picURL = "/question_pic/" + filepath.Base(question.Pic)
	}

	a.logger.Info().
		Str("event", "question_issued").
		Str("ip", ip).
		Str("question_id", question.ID).
		Bool("has_pic", question.Pic != "").
		Bool("has_formula", question.SpecificType == "latex").
		Msg("")

	c.JSON(http.StatusOK, gin.H{
		"question_token": questionToken,
		"specific":       question.Specific,
		"specific_type":  question.SpecificType,
		"pic_url":        picURL,
		"question":       question.Question,
		"placeholder":    question.Placeholder,
		"hint":           question.Hint,
		"expires_in":     cfg.Question.TimeoutSeconds,
	})
}

type VerifyRequest struct {
	QuestionToken string `json:"question_token" binding:"required"`
	Answer        string `json:"answer"         binding:"required"`
	Filename      string `json:"filename"       binding:"required"`
}

func (a *App) handleVerify(c *gin.Context) {
	cfg := a.Config()
	runtime := a.runtimeSnapshot()

	var req VerifyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		a.logger.Warn().
			Str("event", "verify_failed").
			Str("reason", "invalid_request").
			Str("detail", err.Error()).
			Msg("")
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_request", "message": "invalid request body"})
		return
	}

	ip := c.GetString(ClientIPKey)
	if err := validateFilename(req.Filename, cfg.FilesDir); err != nil {
		a.logger.Warn().
			Str("event", "verify_failed").
			Str("reason", "invalid_filename").
			Str("filename", req.Filename).
			Str("detail", err.Error()).
			Msg("")
		c.JSON(http.StatusNotFound, gin.H{"error": "file_not_found", "message": "file not available"})
		return
	}

	if _, err := os.Stat(filepath.Join(cfg.FilesDir, req.Filename)); os.IsNotExist(err) {
		a.logger.Warn().
			Str("event", "verify_failed").
			Str("reason", "file_missing").
			Str("filename", req.Filename).
			Msg("")
		c.JSON(http.StatusNotFound, gin.H{"error": "file_not_found", "message": "file not available"})
		return
	}

	if exceeded, _ := runtime.wrongAnswerLimiter.Peek(ip); exceeded {
		retryAfter := runtime.wrongAnswerLimiter.RetryAfter(ip)
		c.JSON(http.StatusTooManyRequests, gin.H{
			"error":       "rate_limit_exceeded",
			"message":     fmt.Sprintf("too many wrong answers, retry after %d minutes", retryAfter/60+1),
			"retry_after": retryAfter,
		})
		return
	}

	questionID, err := VerifyQuestionToken(req.QuestionToken, req.Answer, ip, cfg.HMACSecret)
	if err != nil {
		reason := "wrong_answer"
		msg := "wrong answer"
		if err == errTokenExpired {
			reason = "token_expired"
			msg = "question token expired"
		} else if err == errWrongAnswer {
			runtime.wrongAnswerLimiter.Inc(ip)
		} else {
			reason = "invalid_token"
			msg = "invalid question token"
		}

		a.logger.Warn().
			Str("event", "verify_failed").
			Str("ip", ip).
			Str("question_id", questionID).
			Str("reason", reason).
			Str("detail", err.Error()).
			Msg("")

		c.JSON(http.StatusBadRequest, gin.H{"error": reason, "message": msg})
		return
	}

	downloadToken := runtime.downloadStore.Issue(req.Filename, ip)
	a.logger.Info().
		Str("event", "verify_success").
		Str("ip", ip).
		Str("question_id", questionID).
		Str("filename", req.Filename).
		Msg("")

	c.JSON(http.StatusOK, gin.H{
		"download_token": downloadToken,
		"expires_in":     cfg.DownloadToken.ExpiresSeconds,
	})
}

type FileInfo struct {
	Name       string    `json:"name"`
	Size       int64     `json:"size"`
	SizeHuman  string    `json:"size_human"`
	ModifiedAt time.Time `json:"modified_at"`
}

func (a *App) handleListFiles(c *gin.Context) {
	cfg := a.Config()
	entries, err := os.ReadDir(cfg.FilesDir)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"files": []FileInfo{}})
		return
	}

	files := make([]FileInfo, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		files = append(files, FileInfo{
			Name:       e.Name(),
			Size:       info.Size(),
			SizeHuman:  humanSize(info.Size()),
			ModifiedAt: info.ModTime().UTC(),
		})
	}
	c.JSON(http.StatusOK, gin.H{"files": files})
}

func (a *App) handleDownload(c *gin.Context) {
	cfg := a.Config()
	runtime := a.runtimeSnapshot()

	filename := strings.TrimPrefix(c.Param("filepath"), "/")
	token := c.Query("token")
	ip := c.GetString(ClientIPKey)

	if token == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "missing_token", "message": "missing download token"})
		return
	}

	expectedFile, err := runtime.downloadStore.Consume(token, ip)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid_token", "message": "invalid or expired token"})
		return
	}
	if expectedFile != filename {
		c.JSON(http.StatusForbidden, gin.H{"error": "filename_mismatch", "message": "filename mismatch"})
		return
	}
	if err := validateFilename(filename, cfg.FilesDir); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_filename", "message": "invalid filename"})
		return
	}

	filePath := filepath.Join(cfg.FilesDir, filename)
	f, err := os.Open(filePath)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "file_not_found", "message": "file not found"})
		return
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal_error"})
		return
	}

	a.logger.Info().
		Str("event", "download_start").
		Str("ip", ip).
		Str("filename", filename).
		Int64("size", info.Size()).
		Msg("")

	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filepath.Base(filename)))
	c.Header("Content-Type", "application/octet-stream")
	c.Header("Content-Length", fmt.Sprintf("%d", info.Size()))
	c.Header("X-Content-Type-Options", "nosniff")
	c.Status(http.StatusOK)
	_, _ = io.Copy(c.Writer, f)
}

func (a *App) handleQuestionPic(c *gin.Context) {
	cfg := a.Config()
	filename := c.Param("filename")
	if err := validateFilename(filename, cfg.PicDir); err != nil {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
		return
	}
	c.Header("Cache-Control", "public, max-age=86400")
	c.File(filepath.Join(cfg.PicDir, filename))
}

func (a *App) handleAdminReload(c *gin.Context) {
	cfg := a.Config()
	if cfg.AdminToken == "" {
		c.JSON(http.StatusForbidden, gin.H{"error": "disabled", "message": "admin reload disabled"})
		return
	}
	if c.GetHeader("Authorization") != "Bearer "+cfg.AdminToken {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized", "message": "invalid admin token"})
		return
	}

	newCfg, err := a.Reload()
	if err != nil {
		a.logger.Error().Err(err).Msg("admin reload failed")
		c.JSON(http.StatusInternalServerError, gin.H{"error": "reload_failed", "message": err.Error()})
		return
	}

	a.logger.Info().
		Str("event", "admin_reload").
		Int("apps_count", len(newCfg.Apps)).
		Msg("config reloaded via api")
	c.JSON(http.StatusOK, gin.H{"message": "ok", "apps_count": len(newCfg.Apps)})
}

func validateFilename(filename, dir string) error {
	if filename == "" {
		return fmt.Errorf("empty filename")
	}
	if filepath.IsAbs(filename) {
		return fmt.Errorf("absolute path not allowed")
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return fmt.Errorf("resolve dir: %w", err)
	}
	absTarget, err := filepath.Abs(filepath.Join(absDir, filename))
	if err != nil {
		return fmt.Errorf("resolve target: %w", err)
	}
	if absTarget != absDir && !strings.HasPrefix(absTarget, absDir+string(filepath.Separator)) {
		return fmt.Errorf("path traversal detected")
	}
	return nil
}

func humanSize(size int64) string {
	const unit = 1024
	if size < unit {
		return fmt.Sprintf("%d B", size)
	}
	div, exp := int64(unit), 0
	for n := size / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(size)/float64(div), "KMGTPE"[exp])
}
