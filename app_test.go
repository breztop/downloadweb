package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/rs/zerolog"
)

func TestAppReloadRebuildsRuntime(t *testing.T) {
	root := t.TempDir()
	questionsDir := filepath.Join(root, "questions")
	picsDir := filepath.Join(root, "pics")
	filesDir := filepath.Join(root, "files")
	frontDir := filepath.Join(root, "front")

	for _, dir := range []string{questionsDir, picsDir, filesDir, frontDir, filepath.Join(frontDir, "css"), filepath.Join(frontDir, "js"), filepath.Join(frontDir, "dl")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}
	if err := os.WriteFile(filepath.Join(frontDir, "index.html"), []byte("ok"), 0o644); err != nil {
		t.Fatalf("write index: %v", err)
	}
	if err := os.WriteFile(filepath.Join(frontDir, "dl", "index.html"), []byte("ok"), 0o644); err != nil {
		t.Fatalf("write dl index: %v", err)
	}

	questionJSON := `[{"id":"q1","question":"1+1?","answers":["2"],"trim_space":true}]`
	if err := os.WriteFile(filepath.Join(questionsDir, "q.json"), []byte(questionJSON), 0o644); err != nil {
		t.Fatalf("write question: %v", err)
	}

	cfgPath := filepath.Join(root, "config.json")
	cfg1 := `{
	"server":{"port":8080,"trusted_proxy_header":"X-Real-IP"},
	"question":{"timeout_seconds":10,"question_dir":"` + filepath.ToSlash(questionsDir) + `"},
	"download_token":{"expires_seconds":60},
	"rate_limit":{
		"question_requests":{"max":30,"window_seconds":3600},
		"download_requests":{"max":10,"window_seconds":3600},
		"wrong_answer":{"max":5,"window_seconds":600}
	},
	"files_dir":"` + filepath.ToSlash(filesDir) + `",
	"pic_dir":"` + filepath.ToSlash(picsDir) + `",
	"front_dir":"` + filepath.ToSlash(frontDir) + `",
	"hmac_secret":"12345678901234567890123456789012",
	"apps":[]
}`
	if err := os.WriteFile(cfgPath, []byte(cfg1), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	app, err := NewApp(cfgPath, zerolog.Nop())
	if err != nil {
		t.Fatalf("new app: %v", err)
	}
	t.Cleanup(app.Close)
	before := app.runtimeSnapshot()

	cfg2 := `{
	"server":{"port":8080,"trusted_proxy_header":"X-Real-IP"},
	"question":{"timeout_seconds":15,"question_dir":"` + filepath.ToSlash(questionsDir) + `"},
	"download_token":{"expires_seconds":120},
	"rate_limit":{
		"question_requests":{"max":3,"window_seconds":60},
		"download_requests":{"max":4,"window_seconds":60},
		"wrong_answer":{"max":2,"window_seconds":60}
	},
	"files_dir":"` + filepath.ToSlash(filesDir) + `",
	"pic_dir":"` + filepath.ToSlash(picsDir) + `",
	"front_dir":"` + filepath.ToSlash(frontDir) + `",
	"hmac_secret":"12345678901234567890123456789012",
	"apps":[]
}`
	if err := os.WriteFile(cfgPath, []byte(cfg2), 0o644); err != nil {
		t.Fatalf("write config2: %v", err)
	}

	newCfg, err := app.Reload()
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if newCfg.Question.TimeoutSeconds != 15 {
		t.Fatalf("expected timeout 15, got %d", newCfg.Question.TimeoutSeconds)
	}

	after := app.runtimeSnapshot()
	if before.downloadStore == after.downloadStore {
		t.Fatal("expected download store to be rebuilt on reload")
	}
	if before.questionLimiter == after.questionLimiter {
		t.Fatal("expected question limiter to be rebuilt on reload")
	}
	if !before.downloadStore.closed.Load() {
		t.Fatal("expected old download store to be closed after reload")
	}
	if !before.questionLimiter.closed.Load() {
		t.Fatal("expected old question limiter to be closed after reload")
	}
	if !before.downloadLimiter.closed.Load() {
		t.Fatal("expected old download limiter to be closed after reload")
	}
	if !before.wrongAnswerLimiter.closed.Load() {
		t.Fatal("expected old wrong-answer limiter to be closed after reload")
	}
}

func TestAppCloseClosesRuntime(t *testing.T) {
	root := t.TempDir()
	questionsDir := filepath.Join(root, "questions")
	picsDir := filepath.Join(root, "pics")
	filesDir := filepath.Join(root, "files")
	frontDir := filepath.Join(root, "front")

	for _, dir := range []string{questionsDir, picsDir, filesDir, frontDir, filepath.Join(frontDir, "css"), filepath.Join(frontDir, "js"), filepath.Join(frontDir, "dl")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}
	if err := os.WriteFile(filepath.Join(frontDir, "index.html"), []byte("ok"), 0o644); err != nil {
		t.Fatalf("write index: %v", err)
	}
	if err := os.WriteFile(filepath.Join(frontDir, "dl", "index.html"), []byte("ok"), 0o644); err != nil {
		t.Fatalf("write dl index: %v", err)
	}
	questionJSON := `[{"id":"q1","question":"1+1?","answers":["2"],"trim_space":true}]`
	if err := os.WriteFile(filepath.Join(questionsDir, "q.json"), []byte(questionJSON), 0o644); err != nil {
		t.Fatalf("write question: %v", err)
	}

	cfgPath := filepath.Join(root, "config.json")
	cfg := `{
	"server":{"port":8080,"trusted_proxy_header":"X-Real-IP"},
	"question":{"timeout_seconds":10,"question_dir":"` + filepath.ToSlash(questionsDir) + `"},
	"download_token":{"expires_seconds":60},
	"rate_limit":{
		"question_requests":{"max":30,"window_seconds":3600},
		"download_requests":{"max":10,"window_seconds":3600},
		"wrong_answer":{"max":5,"window_seconds":600}
	},
	"files_dir":"` + filepath.ToSlash(filesDir) + `",
	"pic_dir":"` + filepath.ToSlash(picsDir) + `",
	"front_dir":"` + filepath.ToSlash(frontDir) + `",
	"hmac_secret":"12345678901234567890123456789012",
	"apps":[]
}`
	if err := os.WriteFile(cfgPath, []byte(cfg), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	app, err := NewApp(cfgPath, zerolog.Nop())
	if err != nil {
		t.Fatalf("new app: %v", err)
	}
	snap := app.runtimeSnapshot()
	app.Close()
	app.Close()

	if !snap.downloadStore.closed.Load() {
		t.Fatal("expected download store to be closed")
	}
	if !snap.questionLimiter.closed.Load() {
		t.Fatal("expected question limiter to be closed")
	}
	if !snap.downloadLimiter.closed.Load() {
		t.Fatal("expected download limiter to be closed")
	}
	if !snap.wrongAnswerLimiter.closed.Load() {
		t.Fatal("expected wrong-answer limiter to be closed")
	}
}
