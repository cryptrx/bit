package adapters_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	commsadapters "github.com/cryptrx/bit/internal/contexts/comms/adapters"
	commsapp "github.com/cryptrx/bit/internal/contexts/comms/application"
	commsdom "github.com/cryptrx/bit/internal/contexts/comms/domain"
	"github.com/cryptrx/bit/internal/platform/events"
)

// fakes
type memThreads struct {
	byID   map[string]commsdom.Thread
	nextID int
}

func newThreads() *memThreads {
	return &memThreads{byID: map[string]commsdom.Thread{}, nextID: 1}
}

func (r *memThreads) CreateThread(_ context.Context, t commsdom.Thread) (string, error) {
	id := "th-" + string(rune('0'+r.nextID))
	r.nextID++
	t.ID = id
	r.byID[id] = t
	return id, nil
}

func (r *memThreads) GetThread(_ context.Context, id string) (commsdom.Thread, error) {
	t, ok := r.byID[id]
	if !ok {
		return commsdom.Thread{}, errors.New("bulunamadı")
	}
	return t, nil
}

func (r *memThreads) UpdateThread(_ context.Context, t commsdom.Thread) error {
	r.byID[t.ID] = t
	return nil
}

func (r *memThreads) ListThreadsFor(context.Context, string, int) ([]commsdom.Thread, error) {
	return nil, nil
}

type memMsgs struct{ list []commsdom.Message }

func (r *memMsgs) Add(_ context.Context, m commsdom.Message) (string, error) {
	m.ID = "msg-1"
	r.list = append(r.list, m)
	return m.ID, nil
}

func (r *memMsgs) List(_ context.Context, threadID string, _ int) ([]commsdom.Message, error) {
	var out []commsdom.Message
	for _, m := range r.list {
		if m.ThreadID == threadID {
			out = append(out, m)
		}
	}
	return out, nil
}

func (r *memMsgs) MarkRead(context.Context, string, time.Time) error { return nil }

type memEv struct{}

func (memEv) Publish(context.Context, ...events.Event) error { return nil }

type tx struct {
	t  commsapp.ThreadRepository
	m  commsapp.MessageRepository
	ev commsapp.EventPublisher
}

func (x tx) Threads() commsapp.ThreadRepository   { return x.t }
func (x tx) Messages() commsapp.MessageRepository { return x.m }
func (x tx) Events() commsapp.EventPublisher      { return x.ev }

type uow struct{ t tx }

func (u uow) Do(ctx context.Context, fn func(context.Context, commsapp.Tx) error) error {
	return fn(ctx, u.t)
}

type clock struct{}

func (clock) Now() time.Time { return time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC) }

func newHandler() (*commsadapters.Handler, *memThreads) {
	th := newThreads()
	u := uow{t: tx{t: th, m: &memMsgs{}, ev: memEv{}}}
	h := commsadapters.NewHandler(
		commsapp.NewOpenThread(u, clock{}),
		commsapp.NewSendMessage(u, clock{}),
		commsapp.NewListMessages(u),
		commsapp.NewCloseThread(u, clock{}),
		th,
	)
	return h, th
}

func postForm(t *testing.T, path string, form url.Values) *http.Request {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return req
}

func TestOpenThread_OK(t *testing.T) {
	t.Parallel()
	h, _ := newHandler()
	form := url.Values{
		"kind":             {"victim_expert"},
		"participant_id":   {"v1", "e1"},
		"participant_role": {"victim", "expert"},
	}
	rec := httptest.NewRecorder()
	h.OpenThread(rec, postForm(t, "/api/comms/threads", form))
	if rec.Code != http.StatusCreated {
		t.Fatalf("kod: %d %s", rec.Code, rec.Body.String())
	}
}

func TestOpenThread_Errors(t *testing.T) {
	t.Parallel()
	h, _ := newHandler()

	// geçersiz tür → 400
	rec := httptest.NewRecorder()
	h.OpenThread(rec, postForm(t, "/", url.Values{"kind": {"bogus"}, "participant_id": {"a", "b"}}))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("tür: %d", rec.Code)
	}

	// tek taraf → 400
	rec2 := httptest.NewRecorder()
	h.OpenThread(rec2, postForm(t, "/", url.Values{"kind": {"triage"}, "participant_id": {"a"}}))
	if rec2.Code != http.StatusBadRequest {
		t.Fatalf("tek taraf: %d", rec2.Code)
	}
}

func TestSendMessage_OK(t *testing.T) {
	t.Parallel()
	h, _ := newHandler()

	// önce görüşme aç
	openRec := httptest.NewRecorder()
	h.OpenThread(openRec, postForm(t, "/", url.Values{
		"kind": {"victim_expert"}, "participant_id": {"v1", "e1"}, "participant_role": {"victim", "expert"},
	}))
	if openRec.Code != http.StatusCreated {
		t.Fatalf("açma: %d", openRec.Code)
	}

	req := postForm(t, "/", url.Values{"sender_id": {"v1"}, "body": {"Merhaba"}})
	req.SetPathValue("id", "th-1")
	rec := httptest.NewRecorder()
	h.SendMessage(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("mesaj: %d %s", rec.Code, rec.Body.String())
	}
}

func TestSendMessage_Forbidden(t *testing.T) {
	t.Parallel()
	h, _ := newHandler()
	openRec := httptest.NewRecorder()
	h.OpenThread(openRec, postForm(t, "/", url.Values{
		"kind": {"triage"}, "participant_id": {"a", "b"}, "participant_role": {"triage", "victim"},
	}))

	req := postForm(t, "/", url.Values{"sender_id": {"hacker"}, "body": {"x"}})
	req.SetPathValue("id", "th-1")
	rec := httptest.NewRecorder()
	h.SendMessage(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("yabancı 403 olmalı: %d", rec.Code)
	}
}

func TestListMessages_OKAndForbidden(t *testing.T) {
	t.Parallel()
	h, _ := newHandler()
	openRec := httptest.NewRecorder()
	h.OpenThread(openRec, postForm(t, "/", url.Values{
		"kind": {"triage"}, "participant_id": {"a", "b"}, "participant_role": {"triage", "victim"},
	}))

	sendReq := postForm(t, "/", url.Values{"sender_id": {"a"}, "body": {"s1"}})
	sendReq.SetPathValue("id", "th-1")
	sendRec := httptest.NewRecorder()
	h.SendMessage(sendRec, sendReq)

	// üye okur
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/?user_id=a", http.NoBody)
	req.SetPathValue("id", "th-1")
	rec := httptest.NewRecorder()
	h.ListMessages(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("liste: %d %s", rec.Code, rec.Body.String())
	}

	// yabancı 403
	req2 := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/?user_id=x", http.NoBody)
	req2.SetPathValue("id", "th-1")
	rec2 := httptest.NewRecorder()
	h.ListMessages(rec2, req2)
	if rec2.Code != http.StatusForbidden {
		t.Fatalf("yabancı: %d", rec2.Code)
	}
}

func TestCloseThread_OKAndConflict(t *testing.T) {
	t.Parallel()
	h, _ := newHandler()
	openRec := httptest.NewRecorder()
	h.OpenThread(openRec, postForm(t, "/", url.Values{
		"kind": {"victim_lawyer"}, "participant_id": {"v", "l"}, "participant_role": {"victim", "lawyer"},
	}))

	for i := 0; i < 2; i++ {
		req := postForm(t, "/", url.Values{"user_id": {"v"}})
		req.SetPathValue("id", "th-1")
		rec := httptest.NewRecorder()
		h.CloseThread(rec, req)
		if i == 0 && rec.Code != http.StatusOK {
			t.Fatalf("ilk kapatma: %d %s", rec.Code, rec.Body.String())
		}
		if i == 1 && rec.Code != http.StatusConflict {
			t.Fatalf("ikinci kapatma 409: %d", rec.Code)
		}
	}
}
