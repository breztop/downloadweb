package main

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"sync"
)

// Question 题目结构
type Question struct {
	ID            string   `json:"id"`
	Category      string   `json:"category"`
	Specific      string   `json:"specific"`
	SpecificType  string   `json:"specific_type"`
	Pic           string   `json:"pic"`
	PicAlt        string   `json:"pic_alt"`
	Question      string   `json:"question"`
	Placeholder   string   `json:"placeholder"`
	Answers       []string `json:"answers"`
	CaseSensitive bool     `json:"case_sensitive"`
	TrimSpace     bool     `json:"trim_space"`
	Hint          string   `json:"hint"`
}

// QuestionBank 全局题库
type QuestionBank struct {
	mu        sync.RWMutex
	questions []*Question
	index     map[string]*Question
	picDir    string
}

func NewQuestionBank(picDir string) *QuestionBank {
	return &QuestionBank{
		index:  make(map[string]*Question),
		picDir: picDir,
	}
}

// Load 加载 questions 目录下所有 .json 文件
func (qb *QuestionBank) Load(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("read question dir %q: %w", dir, err)
	}

	var newQuestions []*Question
	newIndex := make(map[string]*Question)

	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		qs, err := loadQuestionsFromFile(path)
		if err != nil {
			appLogger.Warn().Str("file", path).Err(err).Msg("failed to load question file")
			continue
		}
		for _, q := range qs {
			if _, exists := newIndex[q.ID]; exists {
				appLogger.Warn().
					Str("event", "question_id_conflict").
					Str("question_id", q.ID).
					Str("file", entry.Name()).
					Msg("duplicate question id, skipping")
				continue
			}
			// 校验图片是否存在
			if q.Pic != "" {
				picPath := filepath.Join(qb.picDir, filepath.Base(q.Pic))
				if _, err := os.Stat(picPath); os.IsNotExist(err) {
					appLogger.Warn().
						Str("event", "pic_missing").
						Str("question_id", q.ID).
						Str("path", q.Pic).
						Msg("question pic not found, clearing pic field")
					q.Pic = ""
					q.PicAlt = ""
				}
			}
			newIndex[q.ID] = q
			newQuestions = append(newQuestions, q)
		}
	}

	if len(newQuestions) == 0 {
		return fmt.Errorf("question bank is empty, refusing to start")
	}

	qb.mu.Lock()
	qb.questions = newQuestions
	qb.index = newIndex
	qb.mu.Unlock()

	appLogger.Info().Int("count", len(newQuestions)).Msg("question bank loaded")
	return nil
}

// Random 随机返回一道题
func (qb *QuestionBank) Random() *Question {
	qb.mu.RLock()
	defer qb.mu.RUnlock()
	if len(qb.questions) == 0 {
		return nil
	}
	return qb.questions[rand.Intn(len(qb.questions))]
}

// GetByID 按 ID 获取题目
func (qb *QuestionBank) GetByID(id string) (*Question, bool) {
	qb.mu.RLock()
	defer qb.mu.RUnlock()
	q, ok := qb.index[id]
	return q, ok
}

func loadQuestionsFromFile(path string) ([]*Question, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var qs []*Question
	if err := json.Unmarshal(data, &qs); err != nil {
		return nil, fmt.Errorf("parse %q: %w", path, err)
	}
	for i, q := range qs {
		if q.ID == "" || q.Question == "" || len(q.Answers) == 0 {
			return nil, fmt.Errorf("question[%d] missing required fields (id/question/answers)", i)
		}
		// 默认 trim_space = true
		// （JSON false 是 zero value，因此需要在字段加 omitempty 或在加载后处理）
	}
	return qs, nil
}
