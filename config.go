package main

import (
	"encoding/json"
	"fmt"
	"os"
)

// Config 全局配置结构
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

// DefaultConfig 返回默认配置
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
		FilesDir:   "./front/download_file",
		PicDir:     "./questions/question_pic",
		FrontDir:   "./front",
		HMACSecret: "please-change-to-a-random-strong-secret-key",
	}
}

// LoadConfig 从文件加载配置，不存在时使用默认值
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
	if cfg.HMACSecret == "" || cfg.HMACSecret == "请替换为随机强密钥" {
		return cfg, fmt.Errorf("hmac_secret must be set to a strong random key")
	}
	return cfg, nil
}
