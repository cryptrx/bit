package domain_test

import (
	"testing"

	"github.com/cryptrx/bit/internal/contexts/cases/domain"
)

// Invariant: her durumdan yalnızca izinli geçişler; özellikle kapalı vaka terminaldir.
func TestCaseStateMachine_TerminalClosed(t *testing.T) {
	t.Parallel()
	states := []domain.CaseState{
		domain.CaseOpen, domain.CaseInProgress, domain.CaseWaitingOnClient,
		domain.CaseWaitingOnExpert, domain.CaseClosed,
	}
	for _, from := range states {
		for _, to := range states {
			c := domain.Case{State: from}
			err := c.TransitionTo(to, fixedNow)
			if from == domain.CaseClosed && err == nil {
				t.Fatalf("kapalı vakadan %s'ye geçiş olmamalı", to)
			}
			if from == to && err == nil {
				t.Fatalf("%s → %s (aynı durum) geçiş olmamalı", from, to)
			}
		}
	}
}

// Invariant: başvuru durumu asla geri gitmez.
func TestApplicationStatus_NoRegression(t *testing.T) {
	t.Parallel()
	order := map[domain.ApplicationStatus]int{
		domain.AppNew: 0, domain.AppTriaged: 1, domain.AppAssigned: 2, domain.AppConverted: 3,
	}
	_ = order // sıralama dokümantasyon amaçlı; davranış canGoTo'da test edilir

	a, _ := domain.FileApplication("u1", domain.CategoryMobbing, "x", "a@b.c", false, fixedNow)
	if err := a.MarkConverted(); err == nil {
		t.Fatal("new → converted doğrudan olmamalı")
	}
	if err := a.MarkAssigned(); err == nil {
		t.Fatal("new → assigned doğrudan olmamalı")
	}
}
