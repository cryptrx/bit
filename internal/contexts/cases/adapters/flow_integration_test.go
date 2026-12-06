//go:build integration

package adapters_test

import (
	"context"
	"testing"
	"time"

	"github.com/cryptrx/bit/internal/contexts/cases/adapters"
	"github.com/cryptrx/bit/internal/contexts/cases/application"
)

// Uçtan uca: tüm tx depoları + outbox, gerçek PostgreSQL içinde.
func TestUoW_FullCaseFlow(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	uow := adapters.NewUoW(pool)
	clock := application.NewClock()
	experts := adapters.NewStaticExperts()

	file := application.NewFileApplication(uow, clock)
	triage := application.NewTriageApplication(uow, clock)
	convert := application.NewConvertToCase(uow, clock)
	assign := application.NewAssignExpert(uow, experts, clock)
	schedule := application.NewScheduleAppointment(uow, experts, clock)
	changeState := application.NewChangeCaseState(uow, clock)

	// 1) başvuru
	app, err := file.Execute(ctx, application.FileInput{
		Category: "mobbing", Description: "Sistematik baskı", Contact: "a@b.c",
	})
	if err != nil {
		t.Fatalf("başvuru: %v", err)
	}

	// 2) triage
	triaged, err := triage.Execute(ctx, application.TriageInput{
		ApplicationID: app.ID, Ongoing: true, PhysicalRisk: true, HasEvidence: true,
	})
	if err != nil {
		t.Fatalf("triage: %v", err)
	}
	if triaged.Priority != "critical" {
		t.Fatalf("öncelik: %s", triaged.Priority)
	}

	// 3) vakaya dönüştür
	c, err := convert.Execute(ctx, application.ConvertInput{ApplicationID: app.ID, Title: "Vaka A"})
	if err != nil {
		t.Fatalf("dönüşüm: %v", err)
	}

	// 4) atama
	if _, err = assign.Execute(ctx, application.AssignInput{CaseID: c.ID, ExpertID: "expert-1", Role: "expert"}); err != nil {
		t.Fatalf("atama: %v", err)
	}

	// 5) randevu
	appt, err := schedule.Execute(ctx, application.AppointmentInput{
		CaseID: c.ID, ExpertID: "expert-1", StartsAt: time.Now().Add(48 * time.Hour), DurationMin: 60,
	})
	if err != nil {
		t.Fatalf("randevu: %v", err)
	}
	if appt.Status != "scheduled" {
		t.Fatalf("randevu durumu: %s", appt.Status)
	}

	// 6) durum geçişi
	updated, err := changeState.Execute(ctx, application.StateInput{CaseID: c.ID, State: "in_progress"})
	if err != nil {
		t.Fatalf("durum: %v", err)
	}
	if updated.State != "in_progress" {
		t.Fatalf("vaka durumu: %s", updated.State)
	}

	// 7) doğrudan depo okumaları (tx dışı)
	appRepo := adapters.NewPgApplicationRepo(pool)
	caseRepo := adapters.NewPgCaseRepo(pool)

	if _, getErr := appRepo.Get(ctx, app.ID); getErr != nil {
		t.Fatalf("app get: %v", getErr)
	}
	if list, listErr := appRepo.List(ctx, "converted", 10, 0); listErr != nil || len(list) != 1 {
		t.Fatalf("app list: %v len=%d", listErr, len(list))
	}
	if _, getErr := caseRepo.GetCase(ctx, c.ID); getErr != nil {
		t.Fatalf("case get: %v", getErr)
	}
	if list, listErr := caseRepo.ListCases(ctx, "in_progress", 10, 0); listErr != nil || len(list) != 1 {
		t.Fatalf("case list: %v len=%d", listErr, len(list))
	}
	if asgs, listErr := caseRepo.ListAssignments(ctx, c.ID); listErr != nil || len(asgs) != 1 {
		t.Fatalf("atamalar: %v len=%d", listErr, len(asgs))
	}
	if appts, listErr := caseRepo.ListAppointments(ctx, "expert-1"); listErr != nil || len(appts) != 1 {
		t.Fatalf("randevular: %v len=%d", listErr, len(appts))
	}

	// 8) outbox: tüm olaylar yazıldı mı
	var eventCount int
	if scanErr := pool.QueryRow(ctx, `SELECT count(*) FROM platform_outbox WHERE event_type LIKE 'cases.%'`).Scan(&eventCount); scanErr != nil {
		t.Fatal(scanErr)
	}
	// ApplicationFiled, ApplicationTriaged, CaseOpened, CaseAssigned, AppointmentScheduled, CaseStateChanged
	if eventCount != 6 {
		t.Fatalf("olay sayısı: %d (6 bekleniyor)", eventCount)
	}
}
