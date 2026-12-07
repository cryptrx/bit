// Package domain — identity bağlamının çekirdek kuralları.
// SAF Go: dış paket importu yok (yalnız stdlib).
package domain

import (
	"errors"
	"regexp"
	"strings"

	"github.com/cryptrx/bit/internal/platform/events"
)

// Domain hataları — teknoloji bağımsız.
var (
	ErrInvalidEmail       = errors.New("geçersiz e-posta")
	ErrWeakPassword       = errors.New("zayıf parola")
	ErrEmailAlreadyExists = errors.New("e-posta zaten kayıtlı")
	ErrInvalidCredentials = errors.New("geçersiz kimlik bilgileri")
	ErrPasswordUnchanged  = errors.New("yeni parola mevcut parolayla aynı olamaz")
	ErrInvalidDisplayName = errors.New("görünen ad boş olamaz ve 100 karakteri geçemez")
)

const (
	passwordMinLen = 12
	passwordMaxLen = 128
	maxEmailLen    = 254
)

var emailRe = regexp.MustCompile(`^[^@\s]+@[^@\s.]+(\.[^@\s.]+)+$`)

// Email — değer nesnesi. Normalize edilmiş (lowercase) saklanır.
type Email struct {
	value string
}

// ParseEmail — ham metinden geçerli bir Email üretir.
func ParseEmail(raw string) (Email, error) {
	candidate := strings.ToLower(strings.TrimSpace(raw))
	if candidate == "" || len(candidate) > maxEmailLen || !emailRe.MatchString(candidate) {
		return Email{}, ErrInvalidEmail
	}
	return Email{value: candidate}, nil
}

// String — e-posta metni.
func (e Email) String() string { return e.value }

// LocalPart — @ öncesi.
func (e Email) LocalPart() string {
	at := strings.IndexByte(e.value, '@')
	if at < 0 {
		return e.value
	}
	return e.value[:at]
}

// ValidatePassword — parola politikası (framework'siz iş kuralı).
func ValidatePassword(password string, email Email) error {
	if len(password) < passwordMinLen || len(password) > passwordMaxLen {
		return ErrWeakPassword
	}
	if isAllDigits(password) {
		return ErrWeakPassword
	}
	if strings.EqualFold(password, email.LocalPart()) || strings.EqualFold(password, email.String()) {
		return ErrWeakPassword
	}
	return nil
}

func isAllDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}

// UserAccount — aggregate kökü.
type UserAccount struct {
	ID           string
	Email        Email
	PasswordHash string
	DisplayName  string
	IsActive     bool
}

// NewUserAccount — yeni (henüz kaydedilmemiş) kullanıcı.
func NewUserAccount(email Email, passwordHash, displayName string) UserAccount {
	return UserAccount{
		Email:        email,
		PasswordHash: passwordHash,
		DisplayName:  strings.TrimSpace(displayName),
		IsActive:     true,
	}
}

// UserRegistered — kayıt olayı (paylaşılan çekirdek tipi).
func UserRegistered(userID, email string) events.Event {
	return events.New("identity.UserRegistered", userID, map[string]string{"email": email})
}
