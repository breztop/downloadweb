package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// ─────────────────────────────────────────────
// question_token（无状态 HMAC-SHA256 JWT）
// ─────────────────────────────────────────────

// QuestionClaims JWT 载荷
type QuestionClaims struct {
	QuestionID     string   `json:"qid"`
	AnswerHashList []string `json:"ahs"` // SHA-256 of normalized answers
	ClientIP       string   `json:"cip"`
	jwt.RegisteredClaims
}

// normalizeAnswer 统一化答案（用于哈希比对）
func normalizeAnswer(answer string, caseSensitive, trimSpace bool) string {
	if trimSpace {
		answer = strings.TrimSpace(answer)
	}
	if !caseSensitive {
		answer = strings.ToLower(answer)
	}
	return answer
}

// hashAnswer 对统一化后的答案取 SHA-256
func hashAnswer(normalized string) string {
	h := sha256.Sum256([]byte(normalized))
	return fmt.Sprintf("%x", h)
}

// IssueQuestionToken 签发题目 JWT
func IssueQuestionToken(q *Question, clientIP string, timeoutSec int, secret string) (string, error) {
	var hashes []string
	for _, ans := range q.Answers {
		norm := normalizeAnswer(ans, q.CaseSensitive, q.TrimSpace)
		hashes = append(hashes, hashAnswer(norm))
	}

	now := time.Now()
	claims := QuestionClaims{
		QuestionID:     q.ID,
		AnswerHashList: hashes,
		ClientIP:       clientIP,
		RegisteredClaims: jwt.RegisteredClaims{
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(time.Duration(timeoutSec) * time.Second)),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(secret))
}

// VerifyQuestionToken 验证题目 JWT 并检查答案
// 返回: questionID, error
func VerifyQuestionToken(tokenStr, answer, clientIP, secret string) (string, error) {
	token, err := jwt.ParseWithClaims(tokenStr, &QuestionClaims{}, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return []byte(secret), nil
	})
	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return "", errTokenExpired
		}
		return "", fmt.Errorf("invalid token: %w", err)
	}

	claims, ok := token.Claims.(*QuestionClaims)
	if !ok || !token.Valid {
		return "", fmt.Errorf("invalid claims")
	}

	// IP 一致性校验
	if claims.ClientIP != clientIP {
		return "", fmt.Errorf("ip mismatch")
	}

	// 获取对应题目以取得大小写/空格配置
	q, found := globalQuestionBank.GetByID(claims.QuestionID)
	var caseSensitive, trimSpace bool
	if found {
		caseSensitive = q.CaseSensitive
		trimSpace = q.TrimSpace
	} else {
		// 题目不存在时按宽松模式处理
		trimSpace = true
	}

	// 比对答案哈希
	norm := normalizeAnswer(answer, caseSensitive, trimSpace)
	inputHash := hashAnswer(norm)
	for _, h := range claims.AnswerHashList {
		if h == inputHash {
			return claims.QuestionID, nil
		}
	}
	return claims.QuestionID, errWrongAnswer
}

// 自定义错误变量
var errTokenExpired = fmt.Errorf("token_expired")
var errWrongAnswer = fmt.Errorf("wrong_answer")

// ─────────────────────────────────────────────
// download_token（一次性 UUID，Server-Side 存储）
// ─────────────────────────────────────────────

type downloadTokenEntry struct {
	Filename  string
	ClientIP  string
	ExpiresAt time.Time
	Used      bool
}

// DownloadTokenStore 下载令牌存储（sync.Map）
type DownloadTokenStore struct {
	m          sync.Map
	expiresSec int
}

func NewDownloadTokenStore(expiresSec int) *DownloadTokenStore {
	s := &DownloadTokenStore{expiresSec: expiresSec}
	go s.gcLoop()
	return s
}

// Issue 签发下载令牌，返回 token 字符串
func (s *DownloadTokenStore) Issue(filename, clientIP string) string {
	tok := uuid.NewString()
	s.m.Store(tok, &downloadTokenEntry{
		Filename:  filename,
		ClientIP:  clientIP,
		ExpiresAt: time.Now().Add(time.Duration(s.expiresSec) * time.Second),
	})
	return tok
}

// Consume 验证并消费令牌，只能使用一次
// 返回文件名或错误
func (s *DownloadTokenStore) Consume(tok, clientIP string) (string, error) {
	val, ok := s.m.Load(tok)
	if !ok {
		return "", fmt.Errorf("token not found")
	}
	entry := val.(*downloadTokenEntry)
	if entry.Used {
		return "", fmt.Errorf("token already used")
	}
	if time.Now().After(entry.ExpiresAt) {
		return "", fmt.Errorf("token expired")
	}
	if entry.ClientIP != clientIP {
		return "", fmt.Errorf("ip mismatch")
	}
	entry.Used = true
	return entry.Filename, nil
}

// gcLoop 每 5 分钟清理过期条目
func (s *DownloadTokenStore) gcLoop() {
	ticker := time.NewTicker(5 * time.Minute)
	for range ticker.C {
		now := time.Now()
		s.m.Range(func(k, v any) bool {
			e := v.(*downloadTokenEntry)
			if now.After(e.ExpiresAt) {
				s.m.Delete(k)
			}
			return true
		})
	}
}
