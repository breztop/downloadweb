package main

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"sync"

	"github.com/rs/zerolog"
)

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

type QuestionBank struct {
	mu        sync.RWMutex
	questions []*Question
	index     map[string]*Question
	picDir    string
	logger    zerolog.Logger
}

func NewQuestionBank(picDir string, logger zerolog.Logger) *QuestionBank {
	return &QuestionBank{
		index:  make(map[string]*Question),
		picDir: picDir,
		logger: logger,
	}
}

func (qb *QuestionBank) Load(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("read question dir %q: %w", dir, err)
	}

	newQuestions := make([]*Question, 0)
	newIndex := make(map[string]*Question)
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		qs, err := loadQuestionsFromFile(path)
		if err != nil {
			qb.logger.Warn().Str("file", path).Err(err).Msg("failed to load question file")
			continue
		}
		for _, q := range qs {
			if _, exists := newIndex[q.ID]; exists {
				qb.logger.Warn().
					Str("event", "question_id_conflict").
					Str("question_id", q.ID).
					Str("file", entry.Name()).
					Msg("duplicate question id, skipping")
				continue
			}

			if q.Pic != "" {
				picPath := filepath.Join(qb.picDir, filepath.Base(q.Pic))
				if _, err := os.Stat(picPath); os.IsNotExist(err) {
					qb.logger.Warn().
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

	qb.logger.Info().Int("count", len(newQuestions)).Msg("question bank loaded")
	return nil
}

func (qb *QuestionBank) Random() *Question {
	qb.mu.RLock()
	defer qb.mu.RUnlock()
	if len(qb.questions) == 0 {
		return nil
	}
	return qb.questions[rand.Intn(len(qb.questions))]
}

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
	}
	return qs, nil
}
