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

	legaladapters "github.com/cryptrx/bit/internal/contexts/legal/adapters"
	legalapp "github.com/cryptrx/bit/internal/contexts/legal/application"
	legaldom "github.com/cryptrx/bit/internal/contexts/legal/domain"
	"github.com/cryptrx/bit/internal/platform/events"
)

type memReqs struct {
	byID map[string]legaldom.LegalRequest
	next int
}

func newReqs() *memReqs { return &memReqs{byID: map[string]legaldom.LegalRequest{}, next: 1} }

func (r *memReqs) Create(_ context.Context, req legaldom.LegalRequest) (string, error) {
	id := "req-" + string(rune('0'+r.next))
	r.next++
	req.ID = id
	r.byID[id] = req
	return id, nil
}

func (r *memReqs) Get(_ context.Context, id string) (legaldom.LegalRequest, error) {
	req, ok := r.byID[id]
	if !ok {
		return legaldom.LegalRequest{}, errors.New("yok")
	}
	return req, nil
}

func (r *memReqs) Update(_ context.Context, req legaldom.LegalRequest) error {
	r.byID[req.ID] = req
	return nil
}

func (r *memReqs) ListOpen(context.Context, int) ([]legaldom.LegalRequest, error) {
	var out []legaldom.LegalRequest
	for _, req := range r.byID {
		if req.Status != legaldom.StatusClosed {
			out = append(out, req)
		}
	}
	return out, nil
}

func (r *memReqs) ListByLawyer(context.Context, string) ([]legaldom.LegalRequest, error) {
	return nil, nil
}

type memEv struct{}

func (memEv) Publish(context.Context, ...events.Event) error { return nil }

type tx struct {
	r  legalapp.RequestRepository
	ev legalapp.EventPublisher
}

func (x tx) Requests() legalapp.RequestRepository { return x.r }
func (x tx) Events() legalapp.EventPublisher      { return x.ev }

type uow struct{ t tx }

func (u uow) Do(ctx context.Context, fn func(context.Context, legalapp.Tx) error) error {
	return fn(ctx, u.t)
}

type clock struct{}

func (clock) Now() time.Time { return time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC) }

func newHandler() *legaladapters.Handler {
	r := newReqs()
	u := uow{t: tx{r: r, ev: memEv{}}}
	return legaladapters.NewHandler(
		legalapp.NewCreateRequest(u, clock{}),
		legalapp.NewMatchLawyer(u, legaladapters.NewStaticLawyers(), clock{}),
		legalapp.NewCloseRequest(u, clock{}),
		r,
	)
}

func postForm(t *testing.T, form url.Values) *http.Request {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return req
}

func TestCreate_HTTP(t *testing.T) {
	t.Parallel()
	h := newHandler()
	rec := httptest.NewRecorder()
	h.Create(rec, postForm(t, url.Values{"type": {"compensation"}, "summary": {"tazminat"}, "requester_id": {"u1"}}))
	if rec.Code != http.StatusCreated {
		t.Fatalf("kod: %d %s", rec.Code, rec.Body.String())
	}
	// geçersiz tür → 400
	rec2 := httptest.NewRecorder()
	h.Create(rec2, postForm(t, url.Values{"type": {"bogus"}, "summary": {"x"}}))
	if rec2.Code != http.StatusBadRequest {
		t.Fatalf("tür: %d", rec2.Code)
	}
	// boş özet → 400
	rec3 := httptest.NewRecorder()
	h.Create(rec3, postForm(t, url.Values{"type": {"advisory"}, "summary": {"  "}}))
	if rec3.Code != http.StatusBadRequest {
		t.Fatalf("özet: %d", rec3.Code)
	}
	// geçersiz deadline → 400
	rec4 := httptest.NewRecorder()
	h.Create(rec4, postForm(t, url.Values{"type": {"advisory"}, "summary": {"x"}, "deadline": {"dün"}}))
	if rec4.Code != http.StatusBadRequest {
		t.Fatalf("deadline: %d", rec4.Code)
	}
}

func TestMatch_HTTP(t *testing.T) {
	t.Parallel()
	h := newHandler()
	rec := httptest.NewRecorder()
	h.Create(rec, postForm(t, url.Values{"type": {"compensation"}, "summary": {"x"}}))

	matchReq := postForm(t, url.Values{"lawyer_id": {"lawyer-1"}})
	matchReq.SetPathValue("id", "req-1")
	rec2 := httptest.NewRecorder()
	h.Match(rec2, matchReq)
	if rec2.Code != http.StatusOK {
		t.Fatalf("match: %d %s", rec2.Code, rec2.Body.String())
	}

	// uygun olmayan avukat → 409
	rec3 := httptest.NewRecorder()
	h.Create(rec3, postForm(t, url.Values{"type": {"advisory"}, "summary": {"y"}}))
	badReq := postForm(t, url.Values{"lawyer_id": {"lawyer-2"}})
	badReq.SetPathValue("id", "req-2")
	rec4 := httptest.NewRecorder()
	h.Match(rec4, badReq)
	if rec4.Code != http.StatusConflict {
		t.Fatalf("uygunsuz avukat: %d", rec4.Code)
	}
}

func TestClose_HTTPAndList(t *testing.T) {
	t.Parallel()
	h := newHandler()
	rec := httptest.NewRecorder()
	h.Create(rec, postForm(t, url.Values{"type": {"advisory"}, "summary": {"x"}}))

	closeReq := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", http.NoBody)
	closeReq.SetPathValue("id", "req-1")
	rec2 := httptest.NewRecorder()
	h.Close(rec2, closeReq)
	if rec2.Code != http.StatusOK {
		t.Fatalf("kapatma: %d %s", rec2.Code, rec2.Body.String())
	}

	// ikinci kapatma → 409
	rec3 := httptest.NewRecorder()
	h.Close(rec3, closeReq)
	if rec3.Code != http.StatusConflict {
		t.Fatalf("çift kapatma: %d", rec3.Code)
	}

	// açık liste (kapalı olan yok)
	listRec := httptest.NewRecorder()
	h.List(listRec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody))
	if listRec.Code != http.StatusOK {
		t.Fatalf("liste: %d", listRec.Code)
	}
}
