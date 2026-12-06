package application_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/cryptrx/bit/internal/contexts/comms/application"
	"github.com/cryptrx/bit/internal/contexts/comms/domain"
	"github.com/cryptrx/bit/internal/platform/events"
)

// fakes
type memThreads struct {
	byID   map[string]domain.Thread
	nextID int
}

func newThreads() *memThreads { return &memThreads{byID: map[string]domain.Thread{}, nextID: 1} }

func (r *memThreads) CreateThread(_ context.Context, t domain.Thread) (string, error) {
	id := "th-" + itoa(r.nextID)
	r.nextID++
	t.ID = id
	r.byID[id] = t
	return id, nil
}

func (r *memThreads) GetThread(_ context.Context, id string) (domain.Thread, error) {
	t, ok := r.byID[id]
	if !ok {
		return domain.Thread{}, errors.New("bulunamadı")
	}
	return t, nil
}

func (r *memThreads) UpdateThread(_ context.Context, t domain.Thread) error {
	r.byID[t.ID] = t
	return nil
}

func (r *memThreads) ListThreadsFor(_ context.Context, _ string, _ int) ([]domain.Thread, error) {
	return nil, nil
}

type memMessages struct {
	list   []domain.Message
	nextID int
}

func (r *memMessages) Add(_ context.Context, m domain.Message) (string, error) {
	id := "msg-" + itoa(r.nextID)
	r.nextID++
	m.ID = id
	r.list = append(r.list, m)
	return id, nil
}

func (r *memMessages) List(_ context.Context, threadID string, _ int) ([]domain.Message, error) {
	var out []domain.Message
	for _, m := range r.list {
		if m.ThreadID == threadID {
			out = append(out, m)
		}
	}
	return out, nil
}

func (r *memMessages) MarkRead(context.Context, string, time.Time) error { return nil }

type memEv struct{ got []events.Event }

func (e *memEv) Publish(_ context.Context, evs ...events.Event) error {
	e.got = append(e.got, evs...)
	return nil
}

type memTx struct {
	t  application.ThreadRepository
	m  application.MessageRepository
	ev application.EventPublisher
}

func (x memTx) Threads() application.ThreadRepository   { return x.t }
func (x memTx) Messages() application.MessageRepository { return x.m }
func (x memTx) Events() application.EventPublisher      { return x.ev }

type memUoW struct{ tx application.Tx }

func (u memUoW) Do(ctx context.Context, fn func(context.Context, application.Tx) error) error {
	return fn(ctx, u.tx)
}

type clk struct{ t time.Time }

func (c clk) Now() time.Time { return c.t }

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [12]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

func setup() (memUoW, *memThreads, *memMessages, *memEv) {
	t, m, ev := newThreads(), &memMessages{}, &memEv{}
	return memUoW{tx: memTx{t: t, m: m, ev: ev}}, t, m, ev
}

var fixed = clk{t: time.Date(2026, 2, 1, 10, 0, 0, 0, time.UTC)}

func TestOpenThread_HappyAndEvent(t *testing.T) {
	t.Parallel()
	uow, _, _, ev := setup()
	uc := application.NewOpenThread(uow, fixed)

	dto, err := uc.Execute(context.Background(), application.OpenInput{
		CaseID: "c1", Kind: "victim_expert",
		Participants: map[string]string{"v1": "victim", "e1": "expert"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if dto.ID == "" || dto.State != "open" {
		t.Fatalf("dto: %+v", dto)
	}
	if len(ev.got) != 1 || ev.got[0].Type != "comms.ThreadOpened" {
		t.Fatalf("olay: %+v", ev.got)
	}
}

func TestOpenThread_InvalidKind(t *testing.T) {
	t.Parallel()
	uow, _, _, _ := setup()
	uc := application.NewOpenThread(uow, fixed)
	_, err := uc.Execute(context.Background(), application.OpenInput{
		Kind: "bogus", Participants: map[string]string{"a": "x", "b": "y"},
	})
	if !errors.Is(err, domain.ErrInvalidThreadKind) {
		t.Fatalf("tür: %v", err)
	}
}

func TestSendMessage_Flow(t *testing.T) {
	t.Parallel()
	uow, _, _, ev := setup()
	open := application.NewOpenThread(uow, fixed)
	send := application.NewSendMessage(uow, fixed)

	th, _ := open.Execute(context.Background(), application.OpenInput{
		CaseID: "c1", Kind: "victim_expert",
		Participants: map[string]string{"v1": "victim", "e1": "expert"},
	})
	ev.got = nil
	msg, err := send.Execute(context.Background(), application.SendInput{ThreadID: th.ID, SenderID: "v1", Body: "Merhaba"})
	if err != nil {
		t.Fatal(err)
	}
	if msg.Body != "Merhaba" {
		t.Fatalf("gövde: %q", msg.Body)
	}
	if len(ev.got) != 1 || ev.got[0].Type != "comms.MessageSent" {
		t.Fatalf("olay: %+v", ev.got)
	}
	// PII olayda olmamalı
	if ev.got[0].Payload["length"] != "7" {
		t.Fatalf("uzunluk: %v", ev.got[0].Payload)
	}

	// yabancı gönderemez
	if _, err := send.Execute(context.Background(), application.SendInput{ThreadID: th.ID, SenderID: "x", Body: "hack"}); !errors.Is(err, domain.ErrNotParticipant) {
		t.Fatalf("yabancı: %v", err)
	}
}

func TestListMessages_RequiresParticipant(t *testing.T) {
	t.Parallel()
	uow, _, _, _ := setup()
	open := application.NewOpenThread(uow, fixed)
	send := application.NewSendMessage(uow, fixed)
	list := application.NewListMessages(uow)

	th, _ := open.Execute(context.Background(), application.OpenInput{
		Kind: "triage", Participants: map[string]string{"a": "triage", "b": "victim"},
	})
	_, _ = send.Execute(context.Background(), application.SendInput{ThreadID: th.ID, SenderID: "a", Body: "s1"})
	_, _ = send.Execute(context.Background(), application.SendInput{ThreadID: th.ID, SenderID: "b", Body: "s2"})

	msgs, err := list.Execute(context.Background(), th.ID, "a", 50)
	if err != nil || len(msgs) != 2 {
		t.Fatalf("liste: %v len=%d", err, len(msgs))
	}
	if _, err := list.Execute(context.Background(), th.ID, "stranger", 50); !errors.Is(err, domain.ErrNotParticipant) {
		t.Fatalf("yabancı okuma: %v", err)
	}
}

func TestCloseThread(t *testing.T) {
	t.Parallel()
	uow, threads, _, _ := setup()
	open := application.NewOpenThread(uow, fixed)
	closeUC := application.NewCloseThread(uow, fixed)
	send := application.NewSendMessage(uow, fixed)

	th, _ := open.Execute(context.Background(), application.OpenInput{
		Kind: "victim_lawyer", Participants: map[string]string{"v": "victim", "l": "lawyer"},
	})
	dto, err := closeUC.Execute(context.Background(), th.ID, "v")
	if err != nil || dto.State != "closed" {
		t.Fatalf("kapatma: %v %+v", err, dto)
	}
	if _, err := send.Execute(context.Background(), application.SendInput{ThreadID: th.ID, SenderID: "v", Body: "x"}); !errors.Is(err, domain.ErrThreadClosed) {
		t.Fatalf("kapalıya mesaj: %v", err)
	}
	// yabancı kapatamaz
	th2, _ := open.Execute(context.Background(), application.OpenInput{
		Kind: "triage", Participants: map[string]string{"a": "triage", "b": "victim"},
	})
	if _, err := closeUC.Execute(context.Background(), th2.ID, "x"); !errors.Is(err, domain.ErrNotParticipant) {
		t.Fatalf("yabancı kapatma: %v", err)
	}
	_ = threads
}
