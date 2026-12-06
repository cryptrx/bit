package application_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/cryptrx/bit/internal/contexts/cases/application"
	"github.com/cryptrx/bit/internal/contexts/cases/domain"
	"github.com/cryptrx/bit/internal/platform/events"
)

// --- fake altyapı ---

type fakeAppRepo struct {
	byID   map[string]domain.Application
	nextID int
	err    error
}

func newAppRepo() *fakeAppRepo { return &fakeAppRepo{byID: map[string]domain.Application{}, nextID: 1} }

func (r *fakeAppRepo) Create(_ context.Context, a domain.Application) (string, error) {
	if r.err != nil {
		return "", r.err
	}
	id := "app-" + itoa(r.nextID)
	r.nextID++
	a.ID = id
	r.byID[id] = a
	return id, nil
}

func (r *fakeAppRepo) Get(_ context.Context, id string) (domain.Application, error) {
	a, ok := r.byID[id]
	if !ok {
		return domain.Application{}, errors.New("not found")
	}
	return a, nil
}

func (r *fakeAppRepo) Update(_ context.Context, a domain.Application) error {
	if r.err != nil {
		return r.err
	}
	r.byID[a.ID] = a
	return nil
}

func (r *fakeAppRepo) List(context.Context, string, int, int) ([]domain.Application, error) {
	out := make([]domain.Application, 0, len(r.byID))
	for _, a := range r.byID {
		out = append(out, a)
	}
	return out, nil
}

type fakeCaseRepo struct {
	cases        map[string]domain.Case
	assignments  map[string][]domain.Assignment
	appointments []domain.Appointment
	nextID       int
}

func newCaseRepo() *fakeCaseRepo {
	return &fakeCaseRepo{cases: map[string]domain.Case{}, assignments: map[string][]domain.Assignment{}, nextID: 1}
}

func (r *fakeCaseRepo) CreateCase(_ context.Context, c domain.Case) (string, error) {
	id := "case-" + itoa(r.nextID)
	r.nextID++
	c.ID = id
	r.cases[id] = c
	return id, nil
}

func (r *fakeCaseRepo) GetCase(_ context.Context, id string) (domain.Case, error) {
	c, ok := r.cases[id]
	if !ok {
		return domain.Case{}, errors.New("not found")
	}
	return c, nil
}

func (r *fakeCaseRepo) UpdateCase(_ context.Context, c domain.Case) error {
	r.cases[c.ID] = c
	return nil
}

func (r *fakeCaseRepo) ListCases(context.Context, string, int, int) ([]domain.Case, error) {
	out := make([]domain.Case, 0, len(r.cases))
	for _, c := range r.cases {
		out = append(out, c)
	}
	return out, nil
}

func (r *fakeCaseRepo) ListAssignments(_ context.Context, caseID string) ([]domain.Assignment, error) {
	return r.assignments[caseID], nil
}

func (r *fakeCaseRepo) CreateAssignment(_ context.Context, a domain.Assignment) (string, error) {
	r.assignments[a.CaseID] = append(r.assignments[a.CaseID], a)
	return "asg", nil
}

func (r *fakeCaseRepo) ListAppointments(_ context.Context, _ string) ([]domain.Appointment, error) {
	return r.appointments, nil
}

func (r *fakeCaseRepo) CreateAppointment(_ context.Context, a domain.Appointment) (string, error) {
	a.ID = "appt-" + itoa(r.nextID)
	r.nextID++
	r.appointments = append(r.appointments, a)
	return a.ID, nil
}

type fakeExperts struct {
	byID map[string]domain.Expert
	err  error
}

func (f fakeExperts) GetExpert(_ context.Context, id string) (domain.Expert, error) {
	if f.err != nil {
		return domain.Expert{}, f.err
	}
	e, ok := f.byID[id]
	if !ok {
		return domain.Expert{}, errors.New("expert not found")
	}
	return e, nil
}

type fakePublisher struct {
	published []events.Event
	err       error
}

func (p *fakePublisher) Publish(_ context.Context, evs ...events.Event) error {
	if p.err != nil {
		return p.err
	}
	p.published = append(p.published, evs...)
	return nil
}

type fakeTx struct {
	apps  *fakeAppRepo
	cases *fakeCaseRepo
	ev    *fakePublisher
}

func (t fakeTx) Applications() application.AppRepository { return t.apps }
func (t fakeTx) Cases() application.CaseRepository       { return t.cases }
func (t fakeTx) Events() application.EventPublisher      { return t.ev }

// fakeUOW — gerçek transaction semantiği olmadan Do() çalıştırır.
type fakeUOW struct{ tx fakeTx }

func (u fakeUOW) Do(ctx context.Context, fn func(context.Context, application.Tx) error) error {
	return fn(ctx, u.tx)
}

type fixedClock struct{ t time.Time }

func (c fixedClock) Now() time.Time { return c.t }

func setup() (fakeUOW, *fakeAppRepo, *fakeCaseRepo, *fakePublisher) {
	apps, cases, pub := newAppRepo(), newCaseRepo(), &fakePublisher{}
	return fakeUOW{tx: fakeTx{apps: apps, cases: cases, ev: pub}}, apps, cases, pub
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	digits := ""
	for n > 0 {
		digits = string(rune('0'+n%10)) + digits
		n /= 10
	}
	return digits
}

var clock = fixedClock{t: time.Date(2026, 1, 10, 9, 0, 0, 0, time.UTC)}

// --- testler ---

func TestFileApplication_HappyAndEvent(t *testing.T) {
	t.Parallel()
	uow, _, _, pub := setup()
	uc := application.NewFileApplication(uow, clock)

	dto, err := uc.Execute(context.Background(), application.FileInput{
		ApplicantID: "u1", Category: "mobbing", Description: "İş yerinde baskı", Contact: "a@b.c",
	})
	if err != nil {
		t.Fatal(err)
	}
	if dto.ID == "" || dto.Status != "new" {
		t.Fatalf("dto: %+v", dto)
	}
	if len(pub.published) != 1 || pub.published[0].Type != "cases.ApplicationFiled" {
		t.Fatalf("olay: %+v", pub.published)
	}
}

func TestFileApplication_InvalidCategory(t *testing.T) {
	t.Parallel()
	uow, _, _, _ := setup()
	uc := application.NewFileApplication(uow, clock)
	_, err := uc.Execute(context.Background(), application.FileInput{Category: "xxx", Description: "a"})
	if !errors.Is(err, domain.ErrInvalidCategory) {
		t.Fatalf("kategori: %v", err)
	}
}

func TestTriageApplication_Flow(t *testing.T) {
	t.Parallel()
	uow, _, _, pub := setup()
	file := application.NewFileApplication(uow, clock)
	triage := application.NewTriageApplication(uow, clock)

	created, err := file.Execute(context.Background(), application.FileInput{
		Category: "harassment", Description: "tehdit", Contact: "a@b.c",
	})
	if err != nil {
		t.Fatal(err)
	}
	pub.published = nil

	dto, err := triage.Execute(context.Background(), application.TriageInput{
		ApplicationID: created.ID, Ongoing: true, PhysicalRisk: true, HasEvidence: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	// devam eden(3) + fiziksel(5) + delil(1) = 9 → kritik
	if dto.Priority != "critical" || dto.Score != 9 {
		t.Fatalf("öncelik: %s/%d", dto.Priority, dto.Score)
	}
	if len(pub.published) != 1 || pub.published[0].Type != "cases.ApplicationTriaged" {
		t.Fatalf("olay: %+v", pub.published)
	}
	// ikinci triyaj hata
	if _, err := triage.Execute(context.Background(), application.TriageInput{ApplicationID: created.ID}); !errors.Is(err, domain.ErrAlreadyTriaged) {
		t.Fatalf("ikinci triyaj: %v", err)
	}
}

func TestConvertToCase(t *testing.T) {
	t.Parallel()
	uow, _, _, _ := setup()
	file := application.NewFileApplication(uow, clock)
	triage := application.NewTriageApplication(uow, clock)
	convert := application.NewConvertToCase(uow, clock)

	created, _ := file.Execute(context.Background(), application.FileInput{Category: "mobbing", Description: "x", Contact: "a@b.c"})
	// triyajsız dönüşüm hata
	if _, err := convert.Execute(context.Background(), application.ConvertInput{ApplicationID: created.ID}); !errors.Is(err, domain.ErrNotTriaged) {
		t.Fatalf("triyajsız: %v", err)
	}

	if _, terr := triage.Execute(context.Background(), application.TriageInput{ApplicationID: created.ID, Ongoing: true}); terr != nil {
		t.Fatalf("triage başarısız: %v", terr)
	}
	caseDTO, err := convert.Execute(context.Background(), application.ConvertInput{ApplicationID: created.ID, Title: "Vaka 1"})
	if err != nil {
		t.Fatal(err)
	}
	if caseDTO.State != "open" || caseDTO.Title != "Vaka 1" {
		t.Fatalf("vaka: %+v", caseDTO)
	}
}

func TestAssignExpert_Flow(t *testing.T) {
	t.Parallel()
	uow, _, _, _ := setup()
	file := application.NewFileApplication(uow, clock)
	triage := application.NewTriageApplication(uow, clock)
	convert := application.NewConvertToCase(uow, clock)
	lookup := fakeExperts{byID: map[string]domain.Expert{
		"e1": {ID: "e1", Role: domain.RoleExpert, Active: true},
		"e2": {ID: "e2", Role: domain.RoleExpert, Active: false},
	}}
	assign := application.NewAssignExpert(uow, lookup, clock)

	created, _ := file.Execute(context.Background(), application.FileInput{Category: "mobbing", Description: "x", Contact: "a@b.c"})
	_, _ = triage.Execute(context.Background(), application.TriageInput{ApplicationID: created.ID, Ongoing: true})
	c, _ := convert.Execute(context.Background(), application.ConvertInput{ApplicationID: created.ID})

	if _, err := assign.Execute(context.Background(), application.AssignInput{CaseID: c.ID, ExpertID: "e1", Role: "expert"}); err != nil {
		t.Fatalf("atama: %v", err)
	}
	// aynı rol ikinci kez
	if _, err := assign.Execute(context.Background(), application.AssignInput{CaseID: c.ID, ExpertID: "e1", Role: "expert"}); !errors.Is(err, domain.ErrAlreadyAssigned) {
		t.Fatalf("çift atama: %v", err)
	}
	// pasif uzman
	if _, err := assign.Execute(context.Background(), application.AssignInput{CaseID: c.ID, ExpertID: "e2", Role: "lawyer"}); !errors.Is(err, domain.ErrExpertInactive) {
		t.Fatalf("pasif uzman: %v", err)
	}
	// geçersiz rol
	if _, err := assign.Execute(context.Background(), application.AssignInput{CaseID: c.ID, ExpertID: "e1", Role: "boss"}); err == nil {
		t.Fatal("geçersiz rol hata vermeli")
	}
}

func TestScheduleAppointment_Flow(t *testing.T) {
	t.Parallel()
	uow, _, _, _ := setup()
	file := application.NewFileApplication(uow, clock)
	triage := application.NewTriageApplication(uow, clock)
	convert := application.NewConvertToCase(uow, clock)
	lookup := fakeExperts{byID: map[string]domain.Expert{"e1": {ID: "e1", Active: true}}}
	sched := application.NewScheduleAppointment(uow, lookup, clock)

	created, _ := file.Execute(context.Background(), application.FileInput{Category: "mobbing", Description: "x", Contact: "a@b.c"})
	_, _ = triage.Execute(context.Background(), application.TriageInput{ApplicationID: created.ID})
	c, _ := convert.Execute(context.Background(), application.ConvertInput{ApplicationID: created.ID})

	future := clock.Now().Add(24 * time.Hour)
	dto, err := sched.Execute(context.Background(), application.AppointmentInput{
		CaseID: c.ID, ExpertID: "e1", StartsAt: future, DurationMin: 60,
	})
	if err != nil {
		t.Fatal(err)
	}
	if dto.Status != "scheduled" {
		t.Fatalf("randevu: %+v", dto)
	}
	// çakışma
	if _, err := sched.Execute(context.Background(), application.AppointmentInput{
		CaseID: c.ID, ExpertID: "e1", StartsAt: future.Add(15 * time.Minute), DurationMin: 60,
	}); !errors.Is(err, domain.ErrAppointmentClash) {
		t.Fatalf("çakışma: %v", err)
	}
}

func TestChangeCaseState(t *testing.T) {
	t.Parallel()
	uow, _, cases, pub := setup()
	cases.cases["case-1"] = domain.Case{ID: "case-1", State: domain.CaseOpen}
	uc := application.NewChangeCaseState(uow, clock)

	dto, err := uc.Execute(context.Background(), application.StateInput{CaseID: "case-1", State: "in_progress"})
	if err != nil {
		t.Fatal(err)
	}
	if dto.State != "in_progress" {
		t.Fatalf("durum: %s", dto.State)
	}
	if len(pub.published) != 1 || pub.published[0].Type != "cases.CaseStateChanged" {
		t.Fatalf("olay: %+v", pub.published)
	}
	if _, err := uc.Execute(context.Background(), application.StateInput{CaseID: "case-1", State: "open"}); err == nil {
		t.Fatal("geri geçiş hata vermeli")
	}
}

func TestPortError_PropagatesAndNoEvent(t *testing.T) {
	t.Parallel()
	uow, apps, _, pub := setup()
	apps.err = errors.New("db down")
	uc := application.NewFileApplication(uow, clock)
	if _, err := uc.Execute(context.Background(), application.FileInput{Category: "mobbing", Description: "x", Contact: "a@b.c"}); err == nil {
		t.Fatal("depo hatası yukarı taşınmalı")
	}
	if len(pub.published) != 0 {
		t.Fatal("başarısız işlemde olay yayınlanmamalı")
	}
}
