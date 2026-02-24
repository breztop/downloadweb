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

// ─────────────────────────────────────────────
// GET /api/apps  — 应用列表
// ─────────────────────────────────────────────

func handleGetApps(c *gin.Context) {
	cfg := getCfg()
	items := make([]AppListItem, 0, len(cfg.Apps))
	for _, a := range cfg.Apps {
		keys := make([]string, 0, len(a.Platforms))
		for k := range a.Platforms {
			keys = append(keys, k)
		}
		items = append(items, AppListItem{
			Slug:      a.Slug,
			Name:      a.Name,
			Abbr:      a.Abbr,
			Icon:      a.Icon,
			Tagline:   a.Tagline,
			Desc:      a.Desc,
			Platforms: keys,
		})
	}
	c.JSON(http.StatusOK, gin.H{"apps": items})
}

// ─────────────────────────────────────────────
// GET /api/apps/:slug  — 单个应用详情（含 platforms）
// ─────────────────────────────────────────────

func handleGetApp(c *gin.Context) {
	cfg := getCfg()
	slug := c.Param("slug")
	for _, a := range cfg.Apps {
		if a.Slug == slug {
			// platforms 中附加实时文件大小
			enriched := make(map[string]gin.H, len(a.Platforms))
			for k, p := range a.Platforms {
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
				enriched[k] = gin.H{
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
				"slug":      a.Slug,
				"name":      a.Name,
				"abbr":      a.Abbr,
				"icon":      a.Icon,
				"tagline":   a.Tagline,
				"desc":      a.Desc,
				"platforms": enriched,
			})
			return
		}
	}
	c.JSON(http.StatusNotFound, gin.H{"error": "app_not_found", "message": "应用不存在"})
}

// ─────────────────────────────────────────────
// GET /api/question
// ─────────────────────────────────────────────

func handleGetQuestion(c *gin.Context) {
	q := globalQuestionBank.Random()
	if q == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"error":   "no_questions",
			"message": "题库暂不可用",
		})
		return
	}

	ip := c.GetString(ClientIPKey)
	cfg := getCfg()
	tokenStr, err := IssueQuestionToken(q, ip, cfg.Question.TimeoutSeconds, cfg.HMACSecret)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal_error"})
		return
	}

	picURL := ""
	if q.Pic != "" {
		picURL = "/question_pic/" + filepath.Base(q.Pic)
	}

	appLogger.Info().
		Str("event", "question_issued").
		Str("ip", ip).
		Str("question_id", q.ID).
		Bool("has_pic", q.Pic != "").
		Bool("has_formula", q.SpecificType == "latex").
		Msg("")

	c.JSON(http.StatusOK, gin.H{
		"question_token": tokenStr,
		"specific":       q.Specific,
		"specific_type":  q.SpecificType,
		"pic_url":        picURL,
		"question":       q.Question,
		"placeholder":    q.Placeholder,
		"hint":           q.Hint,
		"expires_in":     cfg.Question.TimeoutSeconds,
	})
}

// ─────────────────────────────────────────────
// POST /api/verify
// ─────────────────────────────────────────────

type VerifyRequest struct {
	QuestionToken string `json:"question_token" binding:"required"`
	Answer        string `json:"answer"         binding:"required"`
	Filename      string `json:"filename"       binding:"required"`
}

func handleVerify(c *gin.Context) {
	cfg := getCfg()
	var req VerifyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		appLogger.Warn().
			Str("event", "verify_failed").
			Str("reason", "invalid_request").
			Str("detail", err.Error()).
			Msg("")
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "invalid_request",
			"message": "请求参数不合法",
		})
		return
	}

	ip := c.GetString(ClientIPKey)

	// 校验文件名安全性
	if err := validateFilename(req.Filename, cfg.FilesDir); err != nil {
		appLogger.Warn().
			Str("event", "verify_failed").
			Str("reason", "invalid_filename").
			Str("filename", req.Filename).
			Str("detail", err.Error()).
			Msg("")
		c.JSON(http.StatusNotFound, gin.H{
			"error":   "file_not_found",
			"message": "指定文件不存在或暂不可用",
		})
		return
	}

	// 文件实际存在性检查（在 token 验证之前，避免浪费答题令牌）
	filePath := filepath.Join(cfg.FilesDir, req.Filename)
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		appLogger.Warn().
			Str("event", "verify_failed").
			Str("reason", "file_missing").
			Str("filename", req.Filename).
			Msg("")
		c.JSON(http.StatusNotFound, gin.H{
			"error":   "file_not_found",
			"message": "文件暂不可用，请联系管理员",
		})
		return
	}

	// 先检查错误答题限速（只查不计数）
	if exceeded, _ := globalWrongAnswerLimiter.Peek(ip); exceeded {
		retryAfter := globalWrongAnswerLimiter.RetryAfter(ip)
		c.JSON(http.StatusTooManyRequests, gin.H{
			"error":       "rate_limit_exceeded",
			"message":     fmt.Sprintf("答题错误过多，请 %d 分钟后再试", retryAfter/60+1),
			"retry_after": retryAfter,
		})
		return
	}

	questionID, err := VerifyQuestionToken(req.QuestionToken, req.Answer, ip, cfg.HMACSecret)

	if err != nil {
		reason := "wrong_answer"
		msg := "答案错误，请重试"
		statusCode := http.StatusBadRequest

		if err == errTokenExpired {
			reason = "token_expired"
			msg = "答题超时（10秒），请重新获取题目"
		} else if err == errWrongAnswer {
			// 记录错误答题次数（限速）
			globalWrongAnswerLimiter.Inc(ip)
		} else {
			// IP 不匹配 / JWT 解析失败等其他错误
			reason = "invalid_token"
			msg = "令牌无效，请重新获取题目"
		}

		appLogger.Warn().
			Str("event", "verify_failed").
			Str("ip", ip).
			Str("reason", reason).
			Str("question_id", questionID).
			Str("detail", err.Error()).
			Msg("")

		c.JSON(statusCode, gin.H{
			"error":   reason,
			"message": msg,
		})
		return
	}

	// 文件已在前面校验，此处无需重复检查

	// 签发下载令牌
	dlToken := globalDownloadStore.Issue(req.Filename, ip)

	appLogger.Info().
		Str("event", "verify_success").
		Str("ip", ip).
		Str("question_id", questionID).
		Str("filename", req.Filename).
		Msg("")

	c.JSON(http.StatusOK, gin.H{
		"download_token": dlToken,
		"expires_in":     cfg.DownloadToken.ExpiresSeconds,
	})
}

// ─────────────────────────────────────────────
// GET /api/files
// ─────────────────────────────────────────────

type FileInfo struct {
	Name       string    `json:"name"`
	Size       int64     `json:"size"`
	SizeHuman  string    `json:"size_human"`
	ModifiedAt time.Time `json:"modified_at"`
}

func handleListFiles(c *gin.Context) {
	cfg := getCfg()
	entries, err := os.ReadDir(cfg.FilesDir)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"files": []FileInfo{}})
		return
	}

	var files []FileInfo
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
	if files == nil {
		files = []FileInfo{}
	}
	c.JSON(http.StatusOK, gin.H{"files": files})
}

// ─────────────────────────────────────────────
// GET /download/:filename?token=xxx
// ─────────────────────────────────────────────

func handleDownload(c *gin.Context) {
	cfg := getCfg()
	// *filepath 参数带前导斜杠，去掉它
	filename := strings.TrimPrefix(c.Param("filepath"), "/")
	token := c.Query("token")
	ip := c.GetString(ClientIPKey)

	if token == "" {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error":   "missing_token",
			"message": "缺少下载令牌",
		})
		return
	}

	// 消费 token
	expectedFile, err := globalDownloadStore.Consume(token, ip)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error":   "invalid_token",
			"message": "下载令牌无效或已过期",
		})
		return
	}

	// 文件名必须与 token 绑定的一致
	if expectedFile != filename {
		c.JSON(http.StatusForbidden, gin.H{
			"error":   "filename_mismatch",
			"message": "文件名与令牌不匹配",
		})
		return
	}

	// 路径安全校验
	if err := validateFilename(filename, cfg.FilesDir); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "invalid_filename",
			"message": "文件名不合法",
		})
		return
	}

	filePath := filepath.Join(cfg.FilesDir, filename)
	f, err := os.Open(filePath)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"error":   "file_not_found",
			"message": "文件不存在",
		})
		return
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal_error"})
		return
	}

	appLogger.Info().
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
	io.Copy(c.Writer, f)
}

// ─────────────────────────────────────────────
// GET /question_pic/:filename
// ─────────────────────────────────────────────

func handleQuestionPic(c *gin.Context) {
	cfg := getCfg()
	filename := c.Param("filename")
	if err := validateFilename(filename, cfg.PicDir); err != nil {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
		return
	}
	filePath := filepath.Join(cfg.PicDir, filename)
	c.Header("Cache-Control", "public, max-age=86400")
	c.File(filePath)
}

// ─────────────────────────────────────────────
// 辅助函数
// ─────────────────────────────────────────────

// validateFilename 校验文件路径安全性，防止路径穿越。
// filename 允许含子目录（如 "cardchess/cardchess.apk"），但必须位于 dir 之内。
func validateFilename(filename, dir string) error {
	if filename == "" {
		return fmt.Errorf("empty filename")
	}
	// 拒绝包含绝对路径标志或 Windows 盘符
	if filepath.IsAbs(filename) {
		return fmt.Errorf("absolute path not allowed")
	}
	// 先将 dir 转换为绝对路径
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return fmt.Errorf("abs dir: %w", err)
	}
	// 将 join 后的路径也转为绝对路径（filepath.Join 会自动处理 .. 等）
	absTarget, err := filepath.Abs(filepath.Join(absDir, filename))
	if err != nil {
		return fmt.Errorf("abs target: %w", err)
	}
	// 确保目标路径在 dir 之内
	if !strings.HasPrefix(absTarget, absDir+string(filepath.Separator)) {
		return fmt.Errorf("path traversal detected")
	}
	return nil
}

// humanSize 人类可读文件大小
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
