package infra

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"strings"

	"github.com/joho/godotenv"
)

// Config は既存の環境変数（backend/.env）から読み込むアプリケーション設定である．
type Config struct {
	Port               string
	Env                string
	DatabaseURL        string
	FrontendURL        string
	GeminiAPIKey       string
	GeminiModel        string
	GoogleClientID     string
	GoogleClientSecret string
	GoogleRedirectURL  string
	VAPIDPublicKey     string
	VAPIDPrivateKey    string
	VAPIDContact       string
}

// LoadConfig は .env（存在する場合）および OS の環境変数から Config を構築する．
func LoadConfig() (*Config, error) {
	_ = godotenv.Load()

	cfg := &Config{
		Port:               getOrDefault("PORT", "8080"),
		Env:                getOrDefault("GO_ENV", "development"),
		DatabaseURL:        strings.TrimSpace(os.Getenv("DATABASE_URL")),
		FrontendURL:        getOrDefault("FRONTEND_URL", "http://localhost:5173"),
		GeminiAPIKey:       strings.TrimSpace(os.Getenv("GEMINI_API_KEY")),
		GeminiModel:        getOrDefault("GEMINI_MODEL", "gemini-2.5-flash"),
		GoogleClientID:     strings.TrimSpace(os.Getenv("GOOGLE_CLIENT_ID")),
		GoogleClientSecret: strings.TrimSpace(os.Getenv("GOOGLE_CLIENT_SECRET")),
		GoogleRedirectURL:  strings.TrimSpace(os.Getenv("GOOGLE_REDIRECT_URL")),
		VAPIDPublicKey:     strings.TrimSpace(os.Getenv("VAPID_PUBLIC_KEY")),
		VAPIDPrivateKey:    strings.TrimSpace(os.Getenv("VAPID_PRIVATE_KEY")),
		// webpush-go 側で自動付与される mailto: との重複を防ぐため事前に除去する
		VAPIDContact: strings.TrimPrefix(getOrDefault("VAPID_CONTACT", "admin@example.com"), "mailto:"),
	}

	if cfg.DatabaseURL == "" {
		return nil, fmt.Errorf("環境変数 DATABASE_URL が設定されていません")
	}

	return cfg, nil
}

// IsProduction は本番環境で動作しているかを返す．
func (c *Config) IsProduction() bool {
	return c.Env == "production"
}

// CronToken は既存環境変数（GOOGLE_CLIENT_SECRET）から導出する内部 Cron 認証用トークンを返す．
// 新しい環境変数を増やさずに /api/internal/cron/tick を第三者から保護するために使用する．
func (c *Config) CronToken() string {
	secret := c.GoogleClientSecret
	if secret == "" {
		secret = c.DatabaseURL
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("uni-steps-internal-cron-v2"))
	return hex.EncodeToString(mac.Sum(nil))
}

func getOrDefault(key, fallback string) string {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	return v
}
