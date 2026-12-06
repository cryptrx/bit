package config_test

import (
	"testing"

	"github.com/cryptrx/bit/internal/config"
)

func TestLoad_RequiresDatabaseURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Setenv("APP_ENV", "development")
	if _, err := config.Load(); err == nil {
		t.Fatal("DATABASE_URL boşsa hata beklenir")
	}
}

func TestLoad_Defaults(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("APP_ENV", "development")
	t.Setenv("HTTP_ADDR", "")
	t.Setenv("BASE_URL", "")

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("hata: %v", err)
	}
	if cfg.HTTPAddr != ":8080" {
		t.Fatalf("varsayılan addr: %q", cfg.HTTPAddr)
	}
	if cfg.IsProd() {
		t.Fatal("development üretim sayılmamalı")
	}
}

func TestLoad_ProdRequiresStrongSecrets(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("APP_ENV", "production")
	t.Setenv("SESSION_SECRET", "short")
	t.Setenv("CSRF_SECRET", "short")
	if _, err := config.Load(); err == nil {
		t.Fatal("üretimde zayıf sır reddedilmeli")
	}

	t.Setenv("SESSION_SECRET", "0123456789abcdef0123456789abcdef")
	t.Setenv("CSRF_SECRET", "fedcba9876543210fedcba9876543210")
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("güçlü sırla hata olmamalı: %v", err)
	}
	if !cfg.IsProd() {
		t.Fatal("production olmalı")
	}
}

func TestLoad_BaseURLTrimsSlash(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("APP_ENV", "development")
	t.Setenv("BASE_URL", "http://example.com/")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.BaseURL != "http://example.com" {
		t.Fatalf("slash kırpılmalı: %q", cfg.BaseURL)
	}
}
