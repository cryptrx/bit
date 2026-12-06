// Package domain — comms bağlamının çekirdek kuralları.
// SAF Go: yalnız stdlib + paylaşılan çekirdek. Framework YOK.
package domain

import (
	"errors"
	"strings"
	"time"

	"github.com/cryptrx/bit/internal/platform/events"
)

// Domain hataları.
var (
	ErrNotParticipant    = errors.New("kullanıcı bu görüşmenin tarafı değil")
	ErrThreadClosed      = errors.New("görüşme kapatılmış")
	ErrEmptyMessage      = errors.New("mesaj boş olamaz")
	ErrMessageTooLong    = errors.New("mesaj 4000 karakteri aşamaz")
	ErrInvalidThreadKind = errors.New("geçersiz görüşme türü")
	ErrNoParticipants    = errors.New("görüşmede en az iki taraf olmalı")
	ErrAlreadyClosed     = errors.New("görüşme zaten kapatılmış")
)

// ThreadKind — görüşme türü.
type ThreadKind string

// Görüşme türleri.
const (
	KindVictimExpert ThreadKind = "victim_expert"
	KindVictimLawyer ThreadKind = "victim_lawyer"
	KindTriage       ThreadKind = "triage"
)

// ParseKind — metinden tür üretir.
func ParseKind(raw string) (ThreadKind, error) {
	k := ThreadKind(strings.ToLower(strings.TrimSpace(raw)))
	switch k {
	case KindVictimExpert, KindVictimLawyer, KindTriage:
		return k, nil
	default:
		return "", ErrInvalidThreadKind
	}
}

// ThreadState — görüşme durumu.
type ThreadState string

// Görüşme durumları.
const (
	ThreadOpen   ThreadState = "open"
	ThreadClosed ThreadState = "closed"
)

// Thread — görüşme aggregate kökü.
type Thread struct {
	ID           string
	CaseID       string
	Kind         ThreadKind
	State        ThreadState
	Participants map[string]string // userID → rol (victim|expert|lawyer|triage)
	OpenedAt     time.Time
	ClosedAt     *time.Time
}

// OpenThread — yeni görüşme açar (en az iki farklı taraf).
func OpenThread(caseID string, kind ThreadKind, participants map[string]string, now time.Time) (Thread, error) {
	if len(participants) < 2 {
		return Thread{}, ErrNoParticipants
	}
	copyParts := make(map[string]string, len(participants))
	for id, role := range participants {
		if strings.TrimSpace(id) == "" {
			return Thread{}, ErrNoParticipants
		}
		copyParts[id] = role
	}
	return Thread{
		CaseID:       caseID,
		Kind:         kind,
		State:        ThreadOpen,
		Participants: copyParts,
		OpenedAt:     now.UTC(),
	}, nil
}

// IsParticipant — kullanıcı taraf mı?
func (t Thread) IsParticipant(userID string) bool {
	_, ok := t.Participants[userID]
	return ok
}

// Close — görüşmeyi kapatır (idempotent değil).
func (t *Thread) Close(now time.Time) error {
	if t.State == ThreadClosed {
		return ErrAlreadyClosed
	}
	t.State = ThreadClosed
	closed := now.UTC()
	t.ClosedAt = &closed
	return nil
}

// Message — değişmez mesaj (gönderildikten sonra düzenlenemez).
type Message struct {
	ID       string
	ThreadID string
	SenderID string
	Body     string
	SentAt   time.Time
	ReadAt   *time.Time
}

// MaxMessageLength — mesaj üst sınırı.
const MaxMessageLength = 4000

// NewMessage — mesaj üretir; kuralları denetler.
func NewMessage(t Thread, senderID, body string, now time.Time) (Message, error) {
	if !t.IsParticipant(senderID) {
		return Message{}, ErrNotParticipant
	}
	if t.State == ThreadClosed {
		return Message{}, ErrThreadClosed
	}
	trimmed := strings.TrimSpace(body)
	if trimmed == "" {
		return Message{}, ErrEmptyMessage
	}
	if len(trimmed) > MaxMessageLength {
		return Message{}, ErrMessageTooLong
	}
	return Message{
		ThreadID: t.ID,
		SenderID: senderID,
		Body:     trimmed,
		SentAt:   now.UTC(),
	}, nil
}

// MarkRead — okundu işaretler (yalnız bir kez etkili).
func (m *Message) MarkRead(now time.Time) {
	if m.ReadAt != nil {
		return
	}
	t := now.UTC()
	m.ReadAt = &t
}

// --- Olaylar ---

// ThreadOpened — görüşme açıldı.
func ThreadOpened(t Thread) events.Event {
	return events.New("comms.ThreadOpened", t.ID, map[string]string{
		"case_id": t.CaseID,
		"kind":    string(t.Kind),
	})
}

// MessageSent — mesaj gönderildi (gövde olaya KONMAZ: PII sızmasın).
func MessageSent(m Message) events.Event {
	return events.New("comms.MessageSent", m.ThreadID, map[string]string{
		"sender_id": m.SenderID,
		"length":    itoa(len(m.Body)),
	})
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [12]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
