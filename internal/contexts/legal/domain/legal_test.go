package domain_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/cryptrx/bit/internal/contexts/legal/domain"
)

var now = time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)

func TestParseRequestType(t *testing.T) {
	t.Parallel()
	for _, s := range []string{"wrongful_termination", "COMPENSATION", " advisory "} {
		if _, err := domain.ParseRequestType(s); err != nil {
			t.Fatalf("%q: %v", s, err)
		}
	}
	if _, err := domain.ParseRequestType("bogus"); !errors.Is(err, domain.ErrInvalidRequestType) {
		t.Fatal("geçersiz tür kabul edildi")
	}
}

func TestNewRequest_Validation(t *testing.T) {
	t.Parallel()
	if _, err := domain.NewRequest("c1", "u1", domain.TypeAdvisory, "   ", nil, now); !errors.Is(err, domain.ErrEmptySummary) {
		t.Fatalf("boş özet: %v", err)
	}
	past := now.Add(-time.Hour)
	if _, err := domain.NewRequest("c1", "u1", domain.TypeAdvisory, "özet", &past, now); !errors.Is(err, domain.ErrDeadlineInPast) {
		t.Fatalf("geçmiş süre: %v", err)
	}
	// uzun özet kırpılır
	long := strings.Repeat("x", domain.MaxSummary+100)
	r, err := domain.NewRequest("c1", "u1", domain.TypeCompensation, long, nil, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Summary) != domain.MaxSummary {
		t.Fatalf("kırpma: %d", len(r.Summary))
	}
	if r.Status != domain.StatusOpen {
		t.Fatalf("durum: %s", r.Status)
	}
}

func TestLawyer_CanTake(t *testing.T) {
	t.Parallel()
	base := domain.Lawyer{ID: "l1", Active: true, Verified: true}

	if err := (domain.Lawyer{ID: "x", Active: false, Verified: true}).CanTake(domain.TypeAdvisory); !errors.Is(err, domain.ErrLawyerNotEligible) {
		t.Fatalf("pasif: %v", err)
	}
	if err := (domain.Lawyer{ID: "x", Active: true, Verified: false}).CanTake(domain.TypeAdvisory); !errors.Is(err, domain.ErrLawyerNotEligible) {
		t.Fatalf("doğrulanmamış: %v", err)
	}
	if err := (domain.Lawyer{ID: "x", Active: true, Verified: true, ActiveCases: 12, MaxCases: 12}).CanTake(domain.TypeAdvisory); !errors.Is(err, domain.ErrLawyerNotEligible) {
		t.Fatalf("kapasite: %v", err)
	}
	// uzmanlık dışı
	base.Specialties = []domain.RequestType{domain.TypeCompensation}
	if err := base.CanTake(domain.TypeAdvisory); !errors.Is(err, domain.ErrLawyerNotEligible) {
		t.Fatalf("uzmanlık: %v", err)
	}
	// uzmanlık içi
	if err := base.CanTake(domain.TypeCompensation); err != nil {
		t.Fatalf("uzmanlık içi: %v", err)
	}
	// uzmanlık boş → genel
	if err := (domain.Lawyer{ID: "g", Active: true, Verified: true}).CanTake(domain.TypeCriminalComplaint); err != nil {
		t.Fatalf("genel: %v", err)
	}
}

func TestRequestLifecycle(t *testing.T) {
	t.Parallel()
	r, _ := domain.NewRequest("c1", "u1", domain.TypeCompensation, "özet", nil, now)
	lawyer := domain.Lawyer{ID: "l1", Active: true, Verified: true}

	// activate önce olmaz
	if err := r.Activate(); !errors.Is(err, domain.ErrInvalidStatus) {
		t.Fatalf("open→active: %v", err)
	}
	// match
	if err := r.Match(lawyer, now); err != nil {
		t.Fatal(err)
	}
	if r.Status != domain.StatusMatched || r.LawyerID != "l1" {
		t.Fatalf("match: %+v", r)
	}
	// ikinci match olmaz
	if err := r.Match(lawyer, now); !errors.Is(err, domain.ErrInvalidStatus) {
		t.Fatalf("çift match: %v", err)
	}
	// activate
	if err := r.Activate(); err != nil {
		t.Fatal(err)
	}
	// close
	if err := r.Close(now); err != nil {
		t.Fatal(err)
	}
	if r.ClosedAt == nil {
		t.Fatal("kapanış zamanı")
	}
	if err := r.Close(now); !errors.Is(err, domain.ErrAlreadyClosed) {
		t.Fatalf("ikinci kapatma: %v", err)
	}
}

func TestDeadlineSoon(t *testing.T) {
	t.Parallel()
	soon := now.Add(10 * 24 * time.Hour)
	r, _ := domain.NewRequest("c1", "u1", domain.TypeAdvisory, "x", &soon, now)
	if !r.DeadlineSoon(now) {
		t.Fatal("10 gün → yakın olmalı")
	}
	far := now.Add(90 * 24 * time.Hour)
	r2, _ := domain.NewRequest("c1", "u1", domain.TypeAdvisory, "x", &far, now)
	if r2.DeadlineSoon(now) {
		t.Fatal("90 gün → yakın olmamalı")
	}
	// kapanmış → yakın değil
	_ = r.Close(now)
	if r.DeadlineSoon(now) {
		t.Fatal("kapalı talep → yakın değil")
	}
}
