package domain_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/cryptrx/bit/internal/contexts/identity/domain"
)

func TestParseEmail(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{"geçerli", "Ali@Example.COM", "ali@example.com", false},
		{"boşluklu", "  ali@example.com  ", "ali@example.com", false},
		{"alt alan", "a.b+c@mail.example.co.uk", "a.b+c@mail.example.co.uk", false},
		{"boş", "", "", true},
		{"at yok", "aliexample.com", "", true},
		{"tld yok", "ali@example", "", true},
		{"boşluk içinde", "ali @example.com", "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := domain.ParseEmail(tc.input)
			if tc.wantErr {
				if !errors.Is(err, domain.ErrInvalidEmail) {
					t.Fatalf("hata bekleniyordu, bulunan: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("beklenmeyen hata: %v", err)
			}
			if got.String() != tc.want {
				t.Fatalf("got %q, want %q", got.String(), tc.want)
			}
		})
	}
}

func TestEmailLocalPart(t *testing.T) {
	t.Parallel()
	e, err := domain.ParseEmail("ali.veli@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if e.LocalPart() != "ali.veli" {
		t.Fatalf("local part: %q", e.LocalPart())
	}
}

func TestValidatePassword(t *testing.T) {
	t.Parallel()
	email, _ := domain.ParseEmail("ali@example.com")
	cases := []struct {
		name    string
		pw      string
		wantErr bool
	}{
		{"geçerli", "CorrectHorseBattery", false},
		{"kısa", "short", true},
		{"tam 12", "1234567890AB", false},
		{"yalnız rakam", "123456789012", true},
		{"emalle aynı", "ali", true},
		{"çok uzun", strings.Repeat("a", 129), true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := domain.ValidatePassword(tc.pw, email)
			if tc.wantErr && !errors.Is(err, domain.ErrWeakPassword) {
				t.Fatalf("zayıf parola bekleniyordu, bulunan: %v", err)
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("beklenmeyen hata: %v", err)
			}
		})
	}
}

func FuzzParseEmail(f *testing.F) {
	f.Add("ali@example.com")
	f.Add("")
	f.Add("@")
	f.Add("a@b.c")
	f.Fuzz(func(t *testing.T, s string) {
		e, err := domain.ParseEmail(s)
		if err != nil {
			return // geçersiz girdi kabul
		}
		// Geçerliyse normalize olmalı ve @ içermeli
		if !strings.Contains(e.String(), "@") {
			t.Fatalf("geçerli e-posta @ içermeli: %q", e.String())
		}
		if e.String() != strings.ToLower(e.String()) {
			t.Fatalf("normalize edilmemiş: %q", e.String())
		}
	})
}

func TestNewUserAccount(t *testing.T) {
	t.Parallel()
	email, _ := domain.ParseEmail("ali@example.com")
	u := domain.NewUserAccount(email, "hash", "  Ali  ")
	if !u.IsActive {
		t.Fatal("yeni hesap aktif olmalı")
	}
	if u.DisplayName != "Ali" {
		t.Fatalf("display name trim edilmeli: %q", u.DisplayName)
	}
}
