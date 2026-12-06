// Package session — imzalı oturum çerezi (stateless).
package session

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"strings"
	"time"
)

const cookieName = "bit_session"

// Manager — oturum imzalama/doğrulama.
type Manager struct {
	secret []byte
	secure bool
	maxAge time.Duration
}

// New — manager üretir.
func New(secret string, secure bool) *Manager {
	return &Manager{
		secret: []byte(secret),
		secure: secure,
		maxAge: 24 * time.Hour,
	}
}

// Set — kullanıcı kimliğini imzalı çereze yazar.
func (m *Manager) Set(w http.ResponseWriter, userID string) {
	payload := base64.RawURLEncoding.EncodeToString([]byte(userID))
	sig := m.sign(payload)
	// Secure değeri config'ten gelir (üretimde true); dinamik olduğu için semgrep göremez.
	//nolint:gosec // Secure config'ten gelir (üretimde true)
	// nosemgrep: go.lang.security.audit.net.cookie-missing-secure.cookie-missing-secure
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    payload + "." + sig,
		Path:     "/",
		HttpOnly: true,
		Secure:   m.secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(m.maxAge.Seconds()),
	})
}

// Get — imzalı çerezden kullanıcı kimliğini okur.
func (m *Manager) Get(r *http.Request) (string, bool) {
	c, err := r.Cookie(cookieName)
	if err != nil {
		return "", false
	}
	parts := strings.SplitN(c.Value, ".", 2)
	if len(parts) != 2 {
		return "", false
	}
	payload, sig := parts[0], parts[1]
	if !hmac.Equal([]byte(sig), []byte(m.sign(payload))) {
		return "", false
	}
	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return "", false
	}
	return string(raw), true
}

// Clear — oturumu siler.
func (m *Manager) Clear(w http.ResponseWriter) {
	//nolint:gosec // Secure config'ten gelir (üretimde true)
	// nosemgrep: go.lang.security.audit.net.cookie-missing-secure.cookie-missing-secure
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: "", Path: "/", HttpOnly: true,
		Secure: m.secure, SameSite: http.SameSiteLaxMode, MaxAge: -1,
	})
}

func (m *Manager) sign(payload string) string {
	mac := hmac.New(sha256.New, m.secret)
	mac.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
