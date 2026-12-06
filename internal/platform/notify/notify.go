// Package notify — bildirim portları (e-posta + SMS) ve adaptörleri.
//
// Uygulama katmanı `Notifier` portuna bağlıdır; gerçek sağlayıcı (Postmark,
// NetGSM) adaptör olarak eklenir. Yerel/geliştirme için `LogNotifier`.
package notify

import (
	"context"
	"errors"
	"log/slog"
	"strings"
)

// Errors.
var (
	ErrNoRecipient  = errors.New("alıcı boş olamaz")
	ErrEmptyMessage = errors.New("mesaj boş olamaz")
	ErrUnsupported  = errors.New("desteklenmeyen kanal")
)

// Message — gönderilecek bildirim.
type Message struct {
	Channel  string // "email" | "sms"
	To       string
	Subject  string // yalnız e-posta
	Body     string
	Template string // opsiyonel şablon adı
	Meta     map[string]string
}

// Notifier — bildirim gönderme portu.
type Notifier interface {
	Send(ctx context.Context, msg Message) error
}

// Validate — mesaj doğrulaması (tüm adaptörler önce çağırır).
func Validate(msg Message) error {
	if strings.TrimSpace(msg.To) == "" {
		return ErrNoRecipient
	}
	if strings.TrimSpace(msg.Body) == "" {
		return ErrEmptyMessage
	}
	switch msg.Channel {
	case "email", "sms":
		return nil
	default:
		return ErrUnsupported
	}
}

// LogNotifier — gönderimi loglar (geliştirme/test). Gerçek gönderim yapmaz.
type LogNotifier struct{}

// Send — loglar.
func (LogNotifier) Send(_ context.Context, msg Message) error {
	if err := Validate(msg); err != nil {
		return err
	}
	// PII: alıcı maskelenir, gövde yalnız uzunluk olarak loglanır.
	slog.Info("bildirim (log adaptörü)",
		"channel", msg.Channel,
		"to", maskRecipient(msg.To),
		"subject", msg.Subject,
		"body_len", len(msg.Body),
		"template", msg.Template)
	return nil
}

// CaptureNotifier — test için gönderilenleri bellekte tutar.
type CaptureNotifier struct {
	Sent []Message
	Fail error
}

// Send — kaydeder.
func (c *CaptureNotifier) Send(_ context.Context, msg Message) error {
	if c.Fail != nil {
		return c.Fail
	}
	if err := Validate(msg); err != nil {
		return err
	}
	c.Sent = append(c.Sent, msg)
	return nil
}

// maskRecipient — e-posta/telefon maskeleme.
func maskRecipient(to string) string {
	if strings.Contains(to, "@") {
		parts := strings.SplitN(to, "@", 2)
		local := parts[0]
		if len(local) > 2 {
			local = string(local[0]) + strings.Repeat("*", len(local)-2) + string(local[len(local)-1])
		}
		return local + "@" + parts[1]
	}
	if len(to) > 4 {
		return strings.Repeat("*", len(to)-4) + to[len(to)-4:]
	}
	return "***"
}
