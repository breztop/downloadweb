package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

const defaultHMACPlaceholder = "change-this-to-a-random-64-char-secret-before-deploying!!"

type Config struct {
	Server        ServerConfig        `json:"server"`
	Question      QuestionConfig      `json:"question"`
	DownloadToken DownloadTokenConfig `json:"download_token"`
	RateLimit     RateLimitConfig     `json:"rate_limit"`
	FilesDir      string              `json:"files_dir"`
	PicDir        string              `json:"pic_dir"`
	HMACSecret    string              `json:"hmac_secret"`
	FrontDir      string              `json:"front_dir"`
	AdminToken    string              `json:"admin_token"`
	Apps          []AppConfig         `json:"apps"`
}

type ServerConfig struct {
	Port               int    `json:"port"`
	TrustedProxyHeader string `json:"trusted_proxy_header"`
}

type QuestionConfig struct {
	TimeoutSeconds int    `json:"timeout_seconds"`
	QuestionDir    string `json:"question_dir"`
}

type DownloadTokenConfig struct {
	ExpiresSeconds int `json:"expires_seconds"`
}

type RateLimitConfig struct {
	QuestionRequests RLRule `json:"question_requests"`
	DownloadRequests RLRule `json:"download_requests"`
	WrongAnswer      RLRule `json:"wrong_answer"`
}

type RLRule struct {
	Max           int `json:"max"`
	WindowSeconds int `json:"window_seconds"`
}

func DefaultConfig() Config {
	return Config{
		Server: ServerConfig{
			Port:               8080,
			TrustedProxyHeader: "X-Real-IP",
		},
		Question: QuestionConfig{
			TimeoutSeconds: 10,
			QuestionDir:    "./questions",
		},
		DownloadToken: DownloadTokenConfig{
			ExpiresSeconds: 60,
		},
		RateLimit: RateLimitConfig{
			QuestionRequests: RLRule{Max: 30, WindowSeconds: 3600},
			DownloadRequests: RLRule{Max: 10, WindowSeconds: 3600},
			WrongAnswer:      RLRule{Max: 5, WindowSeconds: 600},
		},
		FilesDir:   "./download_file",
		PicDir:     "./questions/question_pic",
		FrontDir:   "./front",
		HMACSecret: defaultHMACPlaceholder,
	}
}

func LoadConfig(path string) (Config, error) {
	cfg := DefaultConfig()
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return cfg, fmt.Errorf("read config: %w", err)
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, fmt.Errorf("parse config: %w", err)
	}

	secret := strings.TrimSpace(cfg.HMACSecret)
	if secret == "" || secret == defaultHMACPlaceholder || len(secret) < 32 {
		return cfg, fmt.Errorf("hmac_secret must be set to a strong random key with at least 32 characters")
	}
	return cfg, nil
}
