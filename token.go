package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

type QuestionClaims struct {
	QuestionID     string   `json:"qid"`
	AnswerHashList []string `json:"ahs"`
	ClientIP       string   `json:"cip"`
	CaseSensitive  bool     `json:"cs"`
	TrimSpace      bool     `json:"ts"`
	jwt.RegisteredClaims
}

func normalizeAnswer(answer string, caseSensitive, trimSpace bool) string {
	if trimSpace {
		answer = strings.TrimSpace(answer)
	}
	if !caseSensitive {
		answer = strings.ToLower(answer)
	}
	return answer
}

func hashAnswer(normalized string) string {
	h := sha256.Sum256([]byte(normalized))
	return fmt.Sprintf("%x", h)
}

func IssueQuestionToken(q *Question, clientIP string, timeoutSec int, secret string) (string, error) {
	hashes := make([]string, 0, len(q.Answers))
	for _, ans := range q.Answers {
		norm := normalizeAnswer(ans, q.CaseSensitive, q.TrimSpace)
		hashes = append(hashes, hashAnswer(norm))
	}

	now := time.Now()
	claims := QuestionClaims{
		QuestionID:     q.ID,
		AnswerHashList: hashes,
		ClientIP:       clientIP,
		CaseSensitive:  q.CaseSensitive,
		TrimSpace:      q.TrimSpace,
		RegisteredClaims: jwt.RegisteredClaims{
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(time.Duration(timeoutSec) * time.Second)),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(secret))
}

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
	if claims.ClientIP != clientIP {
		return "", fmt.Errorf("ip mismatch")
	}

	inputHash := hashAnswer(normalizeAnswer(answer, claims.CaseSensitive, claims.TrimSpace))
	for _, h := range claims.AnswerHashList {
		if h == inputHash {
			return claims.QuestionID, nil
		}
	}
	return claims.QuestionID, errWrongAnswer
}

var errTokenExpired = fmt.Errorf("token_expired")
var errWrongAnswer = fmt.Errorf("wrong_answer")

type downloadTokenEntry struct {
	Filename  string
	ClientIP  string
	ExpiresAt time.Time
	Used      bool
}

type DownloadTokenStore struct {
	m          sync.Map
	expiresSec int
	stopCh     chan struct{}
	stopOnce   sync.Once
	closed     atomic.Bool
}

func NewDownloadTokenStore(expiresSec int) *DownloadTokenStore {
	s := &DownloadTokenStore{
		expiresSec: expiresSec,
		stopCh:     make(chan struct{}),
	}
	go s.gcLoop()
	return s
}

func (s *DownloadTokenStore) Close() {
	s.stopOnce.Do(func() {
		close(s.stopCh)
		s.closed.Store(true)
	})
}

func (s *DownloadTokenStore) Issue(filename, clientIP string) string {
	tok := uuid.NewString()
	s.m.Store(tok, &downloadTokenEntry{
		Filename:  filename,
		ClientIP:  clientIP,
		ExpiresAt: time.Now().Add(time.Duration(s.expiresSec) * time.Second),
	})
	return tok
}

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

func (s *DownloadTokenStore) gcLoop() {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			now := time.Now()
			s.m.Range(func(k, v any) bool {
				e := v.(*downloadTokenEntry)
				if now.After(e.ExpiresAt) {
					s.m.Delete(k)
				}
				return true
			})
		case <-s.stopCh:
			return
		}
	}
}
