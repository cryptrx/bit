package application_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/cryptrx/bit/internal/contexts/legal/application"
	"github.com/cryptrx/bit/internal/contexts/legal/domain"
	"github.com/cryptrx/bit/internal/platform/events"
)

type memReqs struct {
	byID   map[string]domain.LegalRequest
	nextID int
}

func newReqs() *memReqs { return &memReqs{byID: map[string]domain.LegalRequest{}, nextID: 1} }

func (r *memReqs) Create(_ context.Context, req domain.LegalRequest) (string, error) {
	id := "req-" + string(rune('0'+r.nextID))
	r.nextID++
	req.ID = id
	r.byID[id] = req
	return id, nil
}

func (r *memReqs) Get(_ context.Context, id string) (domain.LegalRequest, error) {
	req, ok := r.byID[id]
	if !ok {
		return domain.LegalRequest{}, errors.New("bulunamadı")
	}
	return req, nil
}

func (r *memReqs) Update(_ context.Context, req domain.LegalRequest) error {
	r.byID[req.ID] = req
	return nil
}

func (r *memReqs) ListOpen(context.Context, int) ([]domain.LegalRequest, error) { return nil, nil }
func (r *memReqs) ListByLawyer(context.Context, string) ([]domain.LegalRequest, error) {
	return nil, nil
}

type memEv struct{ got []events.Event }

func (e *memEv) Publish(_ context.Context, evs ...events.Event) error {
	e.got = append(e.got, evs...)
	return nil
}

type tx struct {
	r  application.RequestRepository
	ev application.EventPublisher
}

func (x tx) Requests() application.RequestRepository { return x.r }
func (x tx) Events() application.EventPublisher      { return x.ev }

type uow struct{ t tx }

func (u uow) Do(ctx context.Context, fn func(context.Context, application.Tx) error) error {
	return fn(ctx, u.t)
}

type clock struct{}

func (clock) Now() time.Time { return time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC) }

type lawyers map[string]domain.Lawyer

func (l lawyers) GetLawyer(_ context.Context, id string) (domain.Lawyer, error) {
	lw, ok := l[id]
	if !ok {
		return domain.Lawyer{}, errors.New("avukat yok")
	}
	return lw, nil
}

func setup() (uow, *memReqs, *memEv) {
	r, ev := newReqs(), &memEv{}
	return uow{t: tx{r: r, ev: ev}}, r, ev
}

func TestCreateRequest_HappyAndValidation(t *testing.T) {
	t.Parallel()
	u, _, ev := setup()
	uc := application.NewCreateRequest(u, clock{})

	dto, err := uc.Execute(context.Background(), application.CreateInput{
		CaseID: "c1", RequesterID: "u1", Type: "compensation", Summary: "Tazminat talebi",
	})
	if err != nil {
		t.Fatal(err)
	}
	if dto.Status != "open" || dto.Type != "compensation" {
		t.Fatalf("dto: %+v", dto)
	}
	if len(ev.got) != 1 || ev.got[0].Type != "legal.RequestCreated" {
		t.Fatalf("olay: %+v", ev.got)
	}

	// geçersiz tür
	if _, err := uc.Execute(context.Background(), application.CreateInput{Type: "bogus", Summary: "x"}); !errors.Is(err, domain.ErrInvalidRequestType) {
		t.Fatalf("tür: %v", err)
	}
	// boş özet
	if _, err := uc.Execute(context.Background(), application.CreateInput{Type: "advisory", Summary: " "}); !errors.Is(err, domain.ErrEmptySummary) {
		t.Fatalf("özet: %v", err)
	}
}

func TestMatchLawyer_Flow(t *testing.T) {
	t.Parallel()
	u, _, ev := setup()
	create := application.NewCreateRequest(u, clock{})
	lookup := lawyers{
		"l1": {ID: "l1", Active: true, Verified: true},
		"l2": {ID: "l2", Active: false, Verified: true},
		"l3": {ID: "l3", Active: true, Verified: true, Specialties: []domain.RequestType{domain.TypeAdvisory}},
	}
	match := application.NewMatchLawyer(u, lookup, clock{})

	req, _ := create.Execute(context.Background(), application.CreateInput{
		CaseID: "c1", Type: "compensation", Summary: "x",
	})
	ev.got = nil

	// pasif avukat
	if _, err := match.Execute(context.Background(), application.MatchInput{RequestID: req.ID, LawyerID: "l2"}); !errors.Is(err, domain.ErrLawyerNotEligible) {
		t.Fatalf("pasif: %v", err)
	}
	// uzmanlık dışı
	if _, err := match.Execute(context.Background(), application.MatchInput{RequestID: req.ID, LawyerID: "l3"}); !errors.Is(err, domain.ErrLawyerNotEligible) {
		t.Fatalf("uzmanlık: %v", err)
	}
	// başarılı
	dto, err := match.Execute(context.Background(), application.MatchInput{RequestID: req.ID, LawyerID: "l1"})
	if err != nil {
		t.Fatal(err)
	}
	if dto.Status != "matched" || dto.LawyerID != "l1" {
		t.Fatalf("match: %+v", dto)
	}
	if len(ev.got) != 1 || ev.got[0].Type != "legal.RequestMatched" {
		t.Fatalf("olay: %+v", ev.got)
	}
	// ikinci match hata
	if _, err := match.Execute(context.Background(), application.MatchInput{RequestID: req.ID, LawyerID: "l1"}); !errors.Is(err, domain.ErrInvalidStatus) {
		t.Fatalf("çift match: %v", err)
	}
}

func TestCloseRequest(t *testing.T) {
	t.Parallel()
	u, _, ev := setup()
	create := application.NewCreateRequest(u, clock{})
	closeUC := application.NewCloseRequest(u, clock{})

	req, _ := create.Execute(context.Background(), application.CreateInput{Type: "advisory", Summary: "x"})
	dto, err := closeUC.Execute(context.Background(), req.ID)
	if err != nil || dto.Status != "closed" {
		t.Fatalf("kapatma: %v %+v", err, dto)
	}
	// olay "from" taşır
	last := ev.got[len(ev.got)-1]
	if last.Type != "legal.RequestClosed" || last.Payload["from"] != "open" {
		t.Fatalf("olay: %+v", last)
	}
	// ikinci kapatma
	if _, err := closeUC.Execute(context.Background(), req.ID); !errors.Is(err, domain.ErrAlreadyClosed) {
		t.Fatalf("çift kapatma: %v", err)
	}
}
