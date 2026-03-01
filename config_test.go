package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultConfigUsesProjectDownloadDir(t *testing.T) {
	cfg := DefaultConfig()
	if cfg.FilesDir != "./download_file" {
		t.Fatalf("unexpected default files dir: %s", cfg.FilesDir)
	}
}

func TestLoadConfigRejectsWeakSecret(t *testing.T) {
	tmp := t.TempDir()
	path := filepath.Join(tmp, "config.json")
	content := `{"hmac_secret":"short-secret"}`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}
	if _, err := LoadConfig(path); err == nil {
		t.Fatal("expected error for weak secret")
	}
}

func TestLoadConfigAcceptsStrongSecret(t *testing.T) {
	tmp := t.TempDir()
	path := filepath.Join(tmp, "config.json")
	content := `{"hmac_secret":"12345678901234567890123456789012"}`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}
	if _, err := LoadConfig(path); err != nil {
		t.Fatalf("expected config to load: %v", err)
	}
}
