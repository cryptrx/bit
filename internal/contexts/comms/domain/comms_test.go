package domain_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/cryptrx/bit/internal/contexts/comms/domain"
)

var now = time.Date(2026, 2, 1, 10, 0, 0, 0, time.UTC)

func participants() map[string]string {
	return map[string]string{"victim-1": "victim", "expert-1": "expert"}
}

func TestOpenThread_RequiresTwoParties(t *testing.T) {
	t.Parallel()
	if _, err := domain.OpenThread("c1", domain.KindVictimExpert, nil, now); !errors.Is(err, domain.ErrNoParticipants) {
		t.Fatalf("boş taraf: %v", err)
	}
	if _, err := domain.OpenThread("c1", domain.KindVictimExpert, map[string]string{"a": "victim"}, now); !errors.Is(err, domain.ErrNoParticipants) {
		t.Fatalf("tek taraf: %v", err)
	}
	th, err := domain.OpenThread("c1", domain.KindVictimExpert, participants(), now)
	if err != nil || th.State != domain.ThreadOpen {
		t.Fatalf("açma: %v %+v", err, th)
	}
}

func TestParseKind(t *testing.T) {
	t.Parallel()
	for _, k := range []string{"victim_expert", "VICTIM_LAWYER", " triage "} {
		if _, err := domain.ParseKind(k); err != nil {
			t.Fatalf("%q: %v", k, err)
		}
	}
	if _, err := domain.ParseKind("hack"); !errors.Is(err, domain.ErrInvalidThreadKind) {
		t.Fatal("geçersiz tür kabul edildi")
	}
}

func TestNewMessage_Rules(t *testing.T) {
	t.Parallel()
	th, _ := domain.OpenThread("c1", domain.KindVictimExpert, participants(), now)

	// yabancı gönderemez
	if _, err := domain.NewMessage(th, "stranger", "merhaba", now); !errors.Is(err, domain.ErrNotParticipant) {
		t.Fatalf("yabancı: %v", err)
	}
	// boş / sadece boşluk
	if _, err := domain.NewMessage(th, "victim-1", "   ", now); !errors.Is(err, domain.ErrEmptyMessage) {
		t.Fatalf("boş: %v", err)
	}
	// çok uzun
	if _, err := domain.NewMessage(th, "victim-1", strings.Repeat("a", domain.MaxMessageLength+1), now); !errors.Is(err, domain.ErrMessageTooLong) {
		t.Fatalf("uzun: %v", err)
	}
	// geçerli
	m, err := domain.NewMessage(th, "victim-1", "  Merhaba, destek istiyorum.  ", now)
	if err != nil {
		t.Fatal(err)
	}
	if m.Body != "Merhaba, destek istiyorum." {
		t.Fatalf("trim: %q", m.Body)
	}
	if !m.SentAt.Equal(now) {
		t.Fatalf("zaman: %v", m.SentAt)
	}
}

func TestThread_Close(t *testing.T) {
	t.Parallel()
	th, _ := domain.OpenThread("c1", domain.KindTriage, participants(), now)

	if err := th.Close(now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if th.State != domain.ThreadClosed || th.ClosedAt == nil {
		t.Fatalf("kapanış: %+v", th)
	}
	if err := th.Close(now.Add(2 * time.Hour)); !errors.Is(err, domain.ErrAlreadyClosed) {
		t.Fatalf("ikinci kapanış: %v", err)
	}
	// kapalı görüşmeye mesaj gidemez
	if _, err := domain.NewMessage(th, "victim-1", "selam", now); !errors.Is(err, domain.ErrThreadClosed) {
		t.Fatalf("kapalı: %v", err)
	}
}

func TestMessage_MarkReadIdempotent(t *testing.T) {
	t.Parallel()
	th, _ := domain.OpenThread("c1", domain.KindVictimExpert, participants(), now)
	m, _ := domain.NewMessage(th, "expert-1", "Merhaba", now)

	if m.ReadAt != nil {
		t.Fatal("başlangıçta okunmamış olmalı")
	}
	m.MarkRead(now.Add(time.Minute))
	first := *m.ReadAt
	m.MarkRead(now.Add(time.Hour)) // ikinci kez değiştirmemeli
	if !m.ReadAt.Equal(first) {
		t.Fatal("okundu zamanı değiştirilmemeli")
	}
}

func TestMessageSent_EventHasNoPII(t *testing.T) {
	t.Parallel()
	th, _ := domain.OpenThread("c1", domain.KindVictimExpert, participants(), now)
	m, _ := domain.NewMessage(th, "victim-1", "gizli bilgi: TCKN 123", now)

	ev := domain.MessageSent(m)
	if ev.Type != "comms.MessageSent" {
		t.Fatalf("tip: %s", ev.Type)
	}
	for k, v := range ev.Payload {
		if strings.Contains(v, "TCKN") || strings.Contains(v, "123") {
			t.Fatalf("olay PII içeriyor: %s=%s", k, v)
		}
	}
}
