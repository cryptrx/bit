// Package config — ortam değişkenlerinden tip güvenli yapılandırma.
// Sır içermez; yalnız okur ve doğrular.
package config

import (
	"fmt"
	"os"
	"strings"
)

// Config — uygulamanın tüm yapılandırması.
type Config struct {
	AppEnv      string
	HTTPAddr    string
	BaseURL     string
	DatabaseURL string
	RedisURL    string

	SessionSecret string
	CSRFSecret    string

	SMTPURL     string
	S3Endpoint  string
	S3Bucket    string
	S3AccessKey string
	S3SecretKey string

	AnchorBin       string
	AnchorSecretKey string
}

// Load — ortam değişkenlerini okur, doğrular, Config döner.
func Load() (*Config, error) {
	c := &Config{
		AppEnv:          env("APP_ENV", "development"),
		HTTPAddr:        env("HTTP_ADDR", ":8080"),
		BaseURL:         strings.TrimRight(env("BASE_URL", "http://localhost:8080"), "/"),
		DatabaseURL:     os.Getenv("DATABASE_URL"),
		RedisURL:        os.Getenv("REDIS_URL"),
		SessionSecret:   os.Getenv("SESSION_SECRET"),
		CSRFSecret:      os.Getenv("CSRF_SECRET"),
		SMTPURL:         os.Getenv("SMTP_URL"),
		S3Endpoint:      os.Getenv("S3_ENDPOINT"),
		S3Bucket:        os.Getenv("S3_BUCKET"),
		S3AccessKey:     os.Getenv("S3_ACCESS_KEY"),
		S3SecretKey:     os.Getenv("S3_SECRET_KEY"),
		AnchorBin:       env("ANCHOR_BIN", "./bin/bit-anchor"),
		AnchorSecretKey: os.Getenv("ANCHOR_SECRET_KEY"),
	}

	if err := c.validate(); err != nil {
		return nil, err
	}
	return c, nil
}

// IsProd — üretim mi?
func (c *Config) IsProd() bool { return c.AppEnv == "production" }

func (c *Config) validate() error {
	if c.DatabaseURL == "" {
		return fmt.Errorf("DATABASE_URL zorunlu")
	}
	// Üretimde zayıf sır kabul edilmez (denetim P0-2).
	if c.IsProd() {
		if len(c.SessionSecret) < 32 {
			return fmt.Errorf("üretimde SESSION_SECRET 32+ bayt olmalı")
		}
		if len(c.CSRFSecret) < 32 {
			return fmt.Errorf("üretimde CSRF_SECRET 32+ bayt olmalı")
		}
	}
	return nil
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
