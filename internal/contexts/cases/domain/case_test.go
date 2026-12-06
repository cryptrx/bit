package domain_test

import (
	"errors"
	"testing"
	"time"

	"github.com/cryptrx/bit/internal/contexts/cases/domain"
)

func triagedApp(t *testing.T) domain.Application {
	t.Helper()
	a, err := domain.FileApplication("u1", domain.CategoryMobbing, "açıklama", "a@b.c", false, fixedNow)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.TriageApplication(domain.TriageInput{Ongoing: true}, fixedNow); err != nil {
		t.Fatal(err)
	}
	a.ID = "app-1"
	return a
}

func TestOpenCase_RequiresTriage(t *testing.T) {
	t.Parallel()
	a, _ := domain.FileApplication("u1", domain.CategoryMobbing, "x", "a@b.c", false, fixedNow)
	if _, err := domain.OpenCase(a, "", fixedNow); !errors.Is(err, domain.ErrNotTriaged) {
		t.Fatalf("triyajsız vaka: %v", err)
	}
}

func TestOpenCase_Happy(t *testing.T) {
	t.Parallel()
	c, err := domain.OpenCase(triagedApp(t), "", fixedNow)
	if err != nil {
		t.Fatal(err)
	}
	if c.State != domain.CaseOpen || c.ApplicationID != "app-1" {
		t.Fatalf("vaka: %+v", c)
	}
	if c.Title == "" {
		t.Fatal("varsayılan başlık üretilmeli")
	}
}

func TestCase_Transitions(t *testing.T) {
	t.Parallel()
	c, _ := domain.OpenCase(triagedApp(t), "Vaka", fixedNow)

	if err := c.TransitionTo(domain.CaseInProgress, fixedNow); err != nil {
		t.Fatal(err)
	}
	if err := c.TransitionTo(domain.CaseWaitingOnExpert, fixedNow); err != nil {
		t.Fatal(err)
	}
	if err := c.TransitionTo(domain.CaseClosed, fixedNow); err != nil {
		t.Fatal(err)
	}
	if c.ClosedAt == nil {
		t.Fatal("kapanış zamanı set edilmeli")
	}
	// kapalı vaka yeniden açılmaz
	if err := c.TransitionTo(domain.CaseInProgress, fixedNow); !errors.Is(err, domain.ErrInvalidTransition) {
		t.Fatalf("kapalı vaka: %v", err)
	}
}

func TestCase_InvalidTransition(t *testing.T) {
	t.Parallel()
	c, _ := domain.OpenCase(triagedApp(t), "Vaka", fixedNow)
	if err := c.TransitionTo(domain.CaseWaitingOnExpert, fixedNow); !errors.Is(err, domain.ErrInvalidTransition) {
		t.Fatalf("open→waiting_on_expert geçersiz olmalı: %v", err)
	}
}

func TestExpert_CanAccept(t *testing.T) {
	t.Parallel()
	if err := (domain.Expert{Active: false}).CanAccept(); !errors.Is(err, domain.ErrExpertInactive) {
		t.Fatalf("pasif uzman: %v", err)
	}
	if err := (domain.Expert{Active: true, ActiveLoad: 10, MaxLoad: 10}).CanAccept(); !errors.Is(err, domain.ErrExpertAtCapacity) {
		t.Fatalf("dolu uzman: %v", err)
	}
	// MaxLoad 0 → varsayılan 10
	if err := (domain.Expert{Active: true, ActiveLoad: 5}).CanAccept(); err != nil {
		t.Fatalf("varsayılan kapasite: %v", err)
	}
}

func TestAssign_Rules(t *testing.T) {
	t.Parallel()
	c, _ := domain.OpenCase(triagedApp(t), "Vaka", fixedNow)
	c.ID = "case-1"
	expert := domain.Expert{ID: "e1", Role: domain.RoleExpert, Active: true}

	// başarılı atama
	a, err := domain.Assign(c, expert, domain.RoleExpert, nil, fixedNow)
	if err != nil {
		t.Fatal(err)
	}
	if a.CaseID != "case-1" || a.ExpertID != "e1" {
		t.Fatalf("atama: %+v", a)
	}

	// aynı rolde ikinci atama reddedilir
	if _, err := domain.Assign(c, expert, domain.RoleExpert, []domain.Assignment{a}, fixedNow); !errors.Is(err, domain.ErrAlreadyAssigned) {
		t.Fatalf("çift atama: %v", err)
	}

	// farklı rol serbest
	if _, err := domain.Assign(c, expert, domain.RoleLawyer, []domain.Assignment{a}, fixedNow); err != nil {
		t.Fatalf("farklı rol: %v", err)
	}

	// kapalı vaka atanamaz
	c.State = domain.CaseClosed
	if _, err := domain.Assign(c, expert, domain.RoleLawyer, nil, fixedNow); !errors.Is(err, domain.ErrInvalidTransition) {
		t.Fatalf("kapalı vaka atama: %v", err)
	}
}

func TestScheduleAppointment_Rules(t *testing.T) {
	t.Parallel()
	expert := domain.Expert{ID: "e1", Active: true}
	future := fixedNow.Add(48 * time.Hour)

	// geçmiş
	if _, err := domain.ScheduleAppointment("c1", expert, fixedNow.Add(-time.Hour), 60, nil, fixedNow); !errors.Is(err, domain.ErrAppointmentPast) {
		t.Fatalf("geçmiş: %v", err)
	}
	// süre
	if _, err := domain.ScheduleAppointment("c1", expert, future, 20, nil, fixedNow); !errors.Is(err, domain.ErrAppointmentTooLong) {
		t.Fatalf("kısa süre: %v", err)
	}
	if _, err := domain.ScheduleAppointment("c1", expert, future, 200, nil, fixedNow); !errors.Is(err, domain.ErrAppointmentTooLong) {
		t.Fatalf("uzun süre: %v", err)
	}

	// başarılı
	appt, err := domain.ScheduleAppointment("c1", expert, future, 60, nil, fixedNow)
	if err != nil {
		t.Fatal(err)
	}
	if appt.Status != "scheduled" || appt.DurationMin != 60 {
		t.Fatalf("randevu: %+v", appt)
	}

	// çakışma (30 dk sonra)
	if _, err := domain.ScheduleAppointment("c1", expert, future.Add(30*time.Minute), 60, []domain.Appointment{appt}, fixedNow); !errors.Is(err, domain.ErrAppointmentClash) {
		t.Fatalf("çakışma: %v", err)
	}
	// bitişik ama çakışmayan (tam 1 saat sonra)
	if _, err := domain.ScheduleAppointment("c1", expert, future.Add(time.Hour), 60, []domain.Appointment{appt}, fixedNow); err != nil {
		t.Fatalf("bitişik randevu kabul edilmeli: %v", err)
	}
	// iptal edilmiş randevu çakışmaz
	cancelled := appt
	cancelled.Status = "cancelled"
	if _, err := domain.ScheduleAppointment("c1", expert, future.Add(10*time.Minute), 60, []domain.Appointment{cancelled}, fixedNow); err != nil {
		t.Fatalf("iptal edilmis randevu cakismamali: %v", err)
	}
}

func FuzzTriageScore(f *testing.F) {
	f.Add(true, true, true, true, true)
	f.Add(false, false, false, false, false)
	f.Fuzz(func(t *testing.T, ongoing, physical, health, evidence, mgmt bool) {
		score, pri := domain.Triage(domain.TriageInput{
			Ongoing: ongoing, PhysicalRisk: physical, HealthImpact: health,
			HasEvidence: evidence, IsManagement: mgmt,
		})
		if score < 0 || score > 14 {
			t.Fatalf("puan aralık dışı: %d", score)
		}
		if pri == "" {
			t.Fatal("öncelik boş")
		}
	})
}
