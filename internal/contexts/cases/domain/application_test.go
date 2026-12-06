package domain_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/cryptrx/bit/internal/contexts/cases/domain"
)

var fixedNow = time.Date(2026, 1, 10, 9, 0, 0, 0, time.UTC)

func TestParseCategory(t *testing.T) {
	t.Parallel()
	type pair struct {
		in   string
		want domain.Category
	}
	spacedUpper := "  " + "HARASSMENT" + " "
	valid := []pair{
		{"mobbing", domain.CategoryMobbing},
		{spacedUpper, domain.CategoryHarassment},
		{"discrimination", domain.CategoryDiscrimination},
		{"retaliation", domain.CategoryRetaliation},
		{"other", domain.CategoryOther},
	}
	for _, tc := range valid {
		got, err := domain.ParseCategory(tc.in)
		if err != nil || got != tc.want {
			t.Fatalf("%q: got %q err %v", tc.in, got, err)
		}
	}
	for _, bad := range []string{"", "xyz", "mob"} {
		if _, err := domain.ParseCategory(bad); !errors.Is(err, domain.ErrInvalidCategory) {
			t.Fatalf("%q: ErrInvalidCategory bekleniyordu, %v", bad, err)
		}
	}
}

func TestTriage_Scoring(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		in    domain.TriageInput
		score int
		pri   domain.Priority
	}{
		{"hiçbir şey", domain.TriageInput{}, 0, domain.PriorityLow},
		{"delil", domain.TriageInput{HasEvidence: true}, 1, domain.PriorityLow},
		{"yönetim", domain.TriageInput{IsManagement: true}, 2, domain.PriorityLow},
		{"devam eden", domain.TriageInput{Ongoing: true}, 3, domain.PriorityMedium},
		{"devam+sağlık", domain.TriageInput{Ongoing: true, HealthImpact: true}, 6, domain.PriorityHigh},
		{"devam+fiziksel+delil", domain.TriageInput{Ongoing: true, PhysicalRisk: true, HasEvidence: true}, 9, domain.PriorityCritical},
		{"hepsi", domain.TriageInput{Ongoing: true, PhysicalRisk: true, HealthImpact: true, HasEvidence: true, IsManagement: true}, 14, domain.PriorityCritical},
		{"fiziksel+sağlık", domain.TriageInput{PhysicalRisk: true, HealthImpact: true}, 8, domain.PriorityHigh},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			score, pri := domain.Triage(tc.in)
			if score != tc.score || pri != tc.pri {
				t.Fatalf("got %d/%s, want %d/%s", score, pri, tc.score, tc.pri)
			}
		})
	}
}

func TestPriority_SLA(t *testing.T) {
	t.Parallel()
	if domain.PriorityCritical.SLAHours() != 4 ||
		domain.PriorityHigh.SLAHours() != 24 ||
		domain.PriorityMedium.SLAHours() != 72 ||
		domain.PriorityLow.SLAHours() != 120 {
		t.Fatal("SLA saatleri hatalı")
	}
}

func TestFileApplication_Validation(t *testing.T) {
	t.Parallel()
	cat := domain.CategoryMobbing

	if _, err := domain.FileApplication("u1", cat, "   ", "a@b.c", false, fixedNow); !errors.Is(err, domain.ErrEmptyDescription) {
		t.Fatalf("boş açıklama: %v", err)
	}
	if _, err := domain.FileApplication("u1", cat, strings.Repeat("x", 5001), "a@b.c", false, fixedNow); !errors.Is(err, domain.ErrDescriptionTooLong) {
		t.Fatalf("uzun açıklama: %v", err)
	}
	if _, err := domain.FileApplication("u1", cat, "bildirim", "", false, fixedNow); err == nil {
		t.Fatal("iletişimsiz ve anonim değilse hata beklenir")
	}

	a, err := domain.FileApplication("u1", cat, "Açıklama", "a@b.c", false, fixedNow)
	if err != nil {
		t.Fatal(err)
	}
	if a.Status != domain.AppNew || !a.CreatedAt.Equal(fixedNow) {
		t.Fatalf("varsayılanlar hatalı: %+v", a)
	}

	// anonim + iletişimsiz → kabul
	if _, err := domain.FileApplication("", cat, "anonim bildirim", "", true, fixedNow); err != nil {
		t.Fatalf("anonim başvuru kabul edilmeli: %v", err)
	}
}

func TestApplication_TriageFlow(t *testing.T) {
	t.Parallel()
	a, _ := domain.FileApplication("u1", domain.CategoryMobbing, "açıklama", "a@b.c", false, fixedNow)

	if err := a.MarkAssigned(); !errors.Is(err, domain.ErrNotTriaged) {
		t.Fatalf("triyajsız atama: %v", err)
	}

	if err := a.TriageApplication(domain.TriageInput{PhysicalRisk: true, Ongoing: true}, fixedNow); err != nil {
		t.Fatal(err)
	}
	// devam eden (3) + fiziksel risk (5) = 8 → yüksek (kritik için 9+ gerekir)
	if a.Status != domain.AppTriaged || a.Priority != domain.PriorityHigh || a.Score != 8 {
		t.Fatalf("triage sonucu: %+v", a)
	}
	if a.SLAHours != 24 {
		t.Fatalf("SLA: %d", a.SLAHours)
	}
	if err := a.TriageApplication(domain.TriageInput{}, fixedNow); !errors.Is(err, domain.ErrAlreadyTriaged) {
		t.Fatalf("ikinci triyaj: %v", err)
	}
	if err := a.MarkAssigned(); err != nil {
		t.Fatal(err)
	}
	if err := a.MarkConverted(); err != nil {
		t.Fatal(err)
	}
}

func TestApplication_RejectPaths(t *testing.T) {
	t.Parallel()
	a, _ := domain.FileApplication("u1", domain.CategoryOther, "x", "a@b.c", false, fixedNow)
	if err := a.Reject(); err != nil {
		t.Fatal(err)
	}
	if a.Status != domain.AppRejected {
		t.Fatalf("durum: %s", a.Status)
	}
	// reddedilmiş başvuru atanamaz
	if err := a.MarkAssigned(); err == nil {
		t.Fatal("reddedilmiş başvuru atanmamalı")
	}
}

func TestFileApplication_Event(t *testing.T) {
	t.Parallel()
	a := domain.Application{ID: "app-1", Category: domain.CategoryMobbing, Anonymous: true}
	ev := domain.ApplicationFiled(a)
	if ev.Type != "cases.ApplicationFiled" || ev.AggregateID != "app-1" || ev.Payload["anonymous"] != "true" {
		t.Fatalf("olay: %+v", ev)
	}
	if ev.OccurredAt.IsZero() {
		t.Fatal("olay zamanı boş")
	}
}
