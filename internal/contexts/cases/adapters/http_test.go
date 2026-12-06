package adapters_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/cryptrx/bit/internal/contexts/cases/adapters"
	"github.com/cryptrx/bit/internal/contexts/cases/application"
	"github.com/cryptrx/bit/internal/contexts/cases/domain"
	"github.com/cryptrx/bit/internal/platform/events"
)

// --- fake'ler ---

type memApps struct {
	byID   map[string]domain.Application
	nextID int
	err    error
}

func newMemApps() *memApps { return &memApps{byID: map[string]domain.Application{}, nextID: 1} }

func (r *memApps) Create(_ context.Context, a domain.Application) (string, error) {
	if r.err != nil {
		return "", r.err
	}
	id := "app-" + string(rune('0'+r.nextID))
	r.nextID++
	a.ID = id
	r.byID[id] = a
	return id, nil
}

func (r *memApps) Get(_ context.Context, id string) (domain.Application, error) {
	a, ok := r.byID[id]
	if !ok {
		return domain.Application{}, domain.ErrNotTriaged
	}
	return a, nil
}

func (r *memApps) Update(_ context.Context, a domain.Application) error {
	r.byID[a.ID] = a
	return nil
}

func (r *memApps) List(context.Context, string, int, int) ([]domain.Application, error) {
	out := make([]domain.Application, 0, len(r.byID))
	for _, a := range r.byID {
		out = append(out, a)
	}
	return out, nil
}

type memCases struct {
	cases map[string]domain.Case
}

func newMemCases() *memCases { return &memCases{cases: map[string]domain.Case{}} }

func (r *memCases) CreateCase(_ context.Context, c domain.Case) (string, error) {
	id := "case-" + c.Title
	c.ID = id
	r.cases[id] = c
	return id, nil
}

func (r *memCases) GetCase(_ context.Context, id string) (domain.Case, error) {
	c, ok := r.cases[id]
	if !ok {
		return domain.Case{}, domain.ErrInvalidTransition
	}
	return c, nil
}

func (r *memCases) UpdateCase(_ context.Context, c domain.Case) error {
	r.cases[c.ID] = c
	return nil
}

func (r *memCases) ListCases(context.Context, string, int, int) ([]domain.Case, error) {
	return nil, nil
}

func (r *memCases) ListAssignments(context.Context, string) ([]domain.Assignment, error) {
	return nil, nil
}

func (r *memCases) CreateAssignment(context.Context, domain.Assignment) (string, error) {
	return "asg-1", nil
}

func (r *memCases) ListAppointments(context.Context, string) ([]domain.Appointment, error) {
	return nil, nil
}

func (r *memCases) CreateAppointment(context.Context, domain.Appointment) (string, error) {
	return "appt-1", nil
}

type memEv struct{ got []events.Event }

func (e *memEv) Publish(_ context.Context, evs ...events.Event) error {
	e.got = append(e.got, evs...)
	return nil
}

type memTx struct {
	a  application.AppRepository
	c  application.CaseRepository
	ev application.EventPublisher
}

func (t memTx) Applications() application.AppRepository { return t.a }
func (t memTx) Cases() application.CaseRepository       { return t.c }
func (t memTx) Events() application.EventPublisher      { return t.ev }

type memUoW struct{ tx application.Tx }

func (u memUoW) Do(ctx context.Context, fn func(context.Context, application.Tx) error) error {
	return fn(ctx, u.tx)
}

type fixedClock struct{}

func (fixedClock) Now() time.Time { return time.Date(2026, 1, 10, 9, 0, 0, 0, time.UTC) }

func newCasesHandler() (*adapters.Handler, *memApps, *memCases, *memEv) {
	apps, cases, ev := newMemApps(), newMemCases(), &memEv{}
	uow := memUoW{tx: memTx{a: apps, c: cases, ev: ev}}
	clock := fixedClock{}
	return adapters.NewHandler(
		application.NewFileApplication(uow, clock),
		application.NewTriageApplication(uow, clock),
		application.NewConvertToCase(uow, clock),
		application.NewAssignExpert(uow, adapters.NewStaticExperts(), clock),
		application.NewScheduleAppointment(uow, adapters.NewStaticExperts(), clock),
		application.NewChangeCaseState(uow, clock),
		apps, cases,
	), apps, cases, ev
}

func post(t *testing.T, h http.HandlerFunc, path string, form map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	v := url.Values{}
	for k, val := range form {
		v.Set(k, val)
	}
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, strings.NewReader(v.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	h(rec, req)
	return rec
}

// --- testler ---

func TestHandler_FileApplication(t *testing.T) {
	t.Parallel()
	h, _, _, ev := newCasesHandler()

	rec := post(t, h.FileApplication, "/api/cases/applications", map[string]string{
		"category": "mobbing", "description": "Baskı var", "contact": "a@b.c",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("kod: %d gövde: %s", rec.Code, rec.Body.String())
	}
	if len(ev.got) != 1 {
		t.Fatalf("olay: %+v", ev.got)
	}

	// geçersiz kategori → 400
	bad := post(t, h.FileApplication, "/", map[string]string{"category": "zzz", "description": "x"})
	if bad.Code != http.StatusBadRequest {
		t.Fatalf("geçersiz kategori kodu: %d", bad.Code)
	}
}

func TestHandler_TriageConvertAssignScheduleState(t *testing.T) {
	t.Parallel()
	h, _, _, _ := newCasesHandler()

	// başvuru
	rec := post(t, h.FileApplication, "/", map[string]string{
		"category": "mobbing", "description": "Baskı", "contact": "a@b.c",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("başvuru: %d", rec.Code)
	}

	// triage (path değeri SetPathValue ile)
	triageReq := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", strings.NewReader("ongoing=on&physical_risk=on"))
	triageReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	triageReq.SetPathValue("id", "app-1")
	triageRec := httptest.NewRecorder()
	h.Triage(triageRec, triageReq)
	if triageRec.Code != http.StatusOK {
		t.Fatalf("triage: %d %s", triageRec.Code, triageRec.Body.String())
	}

	// dönüştür
	convReq := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", strings.NewReader("title=vaka"))
	convReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	convReq.SetPathValue("id", "app-1")
	convRec := httptest.NewRecorder()
	h.Convert(convRec, convReq)
	if convRec.Code != http.StatusCreated {
		t.Fatalf("convert: %d %s", convRec.Code, convRec.Body.String())
	}

	// atama
	asgReq := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", strings.NewReader("expert_id=expert-1&role=expert"))
	asgReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	asgReq.SetPathValue("id", "case-vaka")
	asgRec := httptest.NewRecorder()
	h.Assign(asgRec, asgReq)
	if asgRec.Code != http.StatusOK {
		t.Fatalf("assign: %d %s", asgRec.Code, asgRec.Body.String())
	}

	// randevu — geçersiz tarih 400
	badReq := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", strings.NewReader("starts_at=xx&expert_id=expert-1"))
	badReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	badReq.SetPathValue("id", "case-vaka")
	badRec := httptest.NewRecorder()
	h.Schedule(badRec, badReq)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("geçersiz tarih: %d", badRec.Code)
	}

	// randevu — geçerli
	okReq := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/",
		strings.NewReader("starts_at=2026-02-01T10:00:00Z&duration_min=60&expert_id=expert-1"))
	okReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	okReq.SetPathValue("id", "case-vaka")
	okRec := httptest.NewRecorder()
	h.Schedule(okRec, okReq)
	if okRec.Code != http.StatusCreated {
		t.Fatalf("randevu: %d %s", okRec.Code, okRec.Body.String())
	}

	// durum
	stReq := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", strings.NewReader("state=in_progress"))
	stReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	stReq.SetPathValue("id", "case-vaka")
	stRec := httptest.NewRecorder()
	h.ChangeState(stRec, stReq)
	if stRec.Code != http.StatusOK {
		t.Fatalf("durum: %d %s", stRec.Code, stRec.Body.String())
	}
}

func TestHandler_ErrorMapping(t *testing.T) {
	t.Parallel()
	h, apps, _, _ := newCasesHandler()

	// depo hatası → 500
	apps.err = errBoom
	rec := post(t, h.FileApplication, "/", map[string]string{"category": "mobbing", "description": "x", "contact": "a@b.c"})
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("depo hatası kodu: %d", rec.Code)
	}

	// triyajsız dönüşüm → 409
	convReq := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", http.NoBody)
	convReq.SetPathValue("id", "yok")
	convRec := httptest.NewRecorder()
	h.Convert(convRec, convReq)
	if convRec.Code != http.StatusConflict && convRec.Code != http.StatusInternalServerError {
		t.Fatalf("dönüşüm hatası kodu: %d", convRec.Code)
	}
}

var errBoom = &boomErr{}

type boomErr struct{}

func (e *boomErr) Error() string { return "boom" }
