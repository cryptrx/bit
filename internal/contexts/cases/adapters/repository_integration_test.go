//go:build integration

package adapters_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/cryptrx/bit/internal/contexts/cases/adapters"
	"github.com/cryptrx/bit/internal/contexts/cases/application"
	"github.com/cryptrx/bit/internal/contexts/cases/domain"
)

// Gerçek PostgreSQL ister: BIT_TEST_DATABASE_URL + goose migration.
func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("BIT_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("BIT_TEST_DATABASE_URL yok — entegrasyon testi atlandı")
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(context.Background(),
		`TRUNCATE appointments, assignments, cases, applications RESTART IDENTITY CASCADE`); err != nil {
		t.Fatalf("truncate: %v", err)
	}
	if _, err := pool.Exec(context.Background(),
		`DELETE FROM platform_outbox WHERE event_type LIKE 'cases.%'`); err != nil {
		t.Fatalf("outbox temizleme: %v", err)
	}
	return pool
}

func TestPgApplicationRepo_CRUD(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	repo := adapters.NewPgApplicationRepo(pool)

	app, err := domain.FileApplication("u1", domain.CategoryMobbing, "açıklama", "a@b.c", false, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	id, err := repo.Create(ctx, app)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if id == "" {
		t.Fatal("id boş")
	}

	got, err := repo.Get(ctx, id)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Category != domain.CategoryMobbing || got.Status != domain.AppNew {
		t.Fatalf("kayıt: %+v", got)
	}

	// triage + update
	if triageErr := got.TriageApplication(domain.TriageInput{Ongoing: true}, time.Now()); triageErr != nil {
		t.Fatal(triageErr)
	}
	if updateErr := repo.Update(ctx, got); updateErr != nil {
		t.Fatalf("update: %v", updateErr)
	}
	after, _ := repo.Get(ctx, id)
	if after.Status != domain.AppTriaged || after.TriagedAt == nil {
		t.Fatalf("güncelleme: %+v", after)
	}

	list, err := repo.List(ctx, "triaged", 10, 0)
	if err != nil || len(list) != 1 {
		t.Fatalf("list: %v len=%d", err, len(list))
	}
}

func TestPgCaseRepo_CRUD(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	caseRepo := adapters.NewPgCaseRepo(pool)

	c := domain.Case{
		SubjectID: "u1", Category: domain.CategoryMobbing, State: domain.CaseOpen,
		Priority: domain.PriorityHigh, Title: "Vaka", OpenedAt: time.Now(),
	}
	id, err := caseRepo.CreateCase(ctx, c)
	if err != nil {
		t.Fatalf("create case: %v", err)
	}

	got, err := caseRepo.GetCase(ctx, id)
	if err != nil || got.Title != "Vaka" {
		t.Fatalf("get case: %v %+v", err, got)
	}

	got.State = domain.CaseInProgress
	if updateErr := caseRepo.UpdateCase(ctx, got); updateErr != nil {
		t.Fatalf("update: %v", updateErr)
	}

	// atama
	if _, asgErr := caseRepo.CreateAssignment(ctx, domain.Assignment{
		CaseID: id, ExpertID: "e1", Role: domain.RoleExpert, AssignedAt: time.Now(),
	}); asgErr != nil {
		t.Fatalf("assign: %v", asgErr)
	}
	list, err := caseRepo.ListAssignments(ctx, id)
	if err != nil || len(list) != 1 {
		t.Fatalf("assignments: %v len=%d", err, len(list))
	}

	// randevu
	if _, apptErr := caseRepo.CreateAppointment(ctx, domain.Appointment{
		CaseID: id, ExpertID: "e1", StartsAt: time.Now().Add(24 * time.Hour), DurationMin: 60, Status: "scheduled",
	}); apptErr != nil {
		t.Fatalf("appointment: %v", apptErr)
	}
	appts, err := caseRepo.ListAppointments(ctx, "e1")
	if err != nil || len(appts) != 1 {
		t.Fatalf("appointments: %v len=%d", err, len(appts))
	}

	cases, err := caseRepo.ListCases(ctx, "in_progress", 10, 0)
	if err != nil || len(cases) != 1 {
		t.Fatalf("list cases: %v len=%d", err, len(cases))
	}
}

func TestUoW_CommitAndRollback(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	uow := adapters.NewUoW(pool)

	// commit: başvuru + olay aynı transaction
	err := uow.Do(ctx, func(ctx context.Context, tx application.Tx) error {
		app, _ := domain.FileApplication("u1", domain.CategoryMobbing, "x", "a@b.c", false, time.Now())
		id, createErr := tx.Applications().Create(ctx, app)
		if createErr != nil {
			return createErr
		}
		app.ID = id
		return tx.Events().Publish(ctx, domain.ApplicationFiled(app))
	})
	if err != nil {
		t.Fatalf("uow commit: %v", err)
	}

	var apps, evs int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM applications`).Scan(&apps)
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM platform_outbox WHERE event_type='cases.ApplicationFiled'`).Scan(&evs)
	if apps != 1 || evs != 1 {
		t.Fatalf("commit sonrası apps=%d evs=%d", apps, evs)
	}

	// rollback: hata → hiçbir şey yazılmamalı
	err = uow.Do(ctx, func(ctx context.Context, tx application.Tx) error {
		app, _ := domain.FileApplication("u2", domain.CategoryMobbing, "y", "c@d.e", false, time.Now())
		if _, createErr := tx.Applications().Create(ctx, app); createErr != nil {
			return createErr
		}
		return errRollback // bilinçli hata
	})
	if err == nil {
		t.Fatal("hata bekleniyordu")
	}
	var appsAfter int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM applications`).Scan(&appsAfter)
	if appsAfter != 1 {
		t.Fatalf("rollback sonrası apps=%d (1 olmalı)", appsAfter)
	}
}

var errRollback = errors.New("rollback testi")

func TestStaticExperts(t *testing.T) {
	t.Parallel()
	s := adapters.NewStaticExperts()
	e, err := s.GetExpert(context.Background(), "expert-1")
	if err != nil || e.ID != "expert-1" {
		t.Fatalf("uzman: %v %+v", err, e)
	}
	if _, err := s.GetExpert(context.Background(), "yok"); err == nil {
		t.Fatal("bilinmeyen uzman hata vermeli")
	}
}
