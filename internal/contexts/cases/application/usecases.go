package application

import (
	"context"
	"fmt"
	"time"

	"github.com/cryptrx/bit/internal/contexts/cases/domain"
)

// DTO'lar — HTTP/DB'den bağımsız taşıma nesneleri.

// AppDTO — başvuru görünümü.
type AppDTO struct {
	ID          string    `json:"id"`
	Category    string    `json:"category"`
	Description string    `json:"description"`
	Anonymous   bool      `json:"anonymous"`
	Status      string    `json:"status"`
	Priority    string    `json:"priority"`
	Score       int       `json:"score"`
	SLAHours    int       `json:"sla_hours"`
	CreatedAt   time.Time `json:"created_at"`
}

func toAppDTO(a domain.Application) AppDTO {
	return AppDTO{
		ID: a.ID, Category: string(a.Category), Description: a.Description,
		Anonymous: a.Anonymous, Status: string(a.Status), Priority: string(a.Priority),
		Score: a.Score, SLAHours: a.SLAHours, CreatedAt: a.CreatedAt,
	}
}

// CaseDTO — vaka görünümü.
type CaseDTO struct {
	ID            string    `json:"id"`
	ApplicationID string    `json:"application_id"`
	Category      string    `json:"category"`
	State         string    `json:"state"`
	Priority      string    `json:"priority"`
	Title         string    `json:"title"`
	OpenedAt      time.Time `json:"opened_at"`
}

func toCaseDTO(c domain.Case) CaseDTO {
	return CaseDTO{
		ID: c.ID, ApplicationID: c.ApplicationID, Category: string(c.Category),
		State: string(c.State), Priority: string(c.Priority), Title: c.Title, OpenedAt: c.OpenedAt,
	}
}

// --- Use case: FileApplication ---

// FileInput — başvuru isteği.
type FileInput struct {
	ApplicantID string
	Category    string
	Description string
	Contact     string
	Anonymous   bool
}

// FileApplication — yeni başvuru kaydı.
type FileApplication struct {
	uow   UnitOfWork
	clock Clock
}

// NewFileApplication — bağımlılıkları enjekte eder.
func NewFileApplication(uow UnitOfWork, clock Clock) *FileApplication {
	return &FileApplication{uow: uow, clock: clock}
}

// Execute — başvuruyu doğrular, kaydeder, olay yayınlar.
func (uc *FileApplication) Execute(ctx context.Context, in FileInput) (AppDTO, error) {
	category, err := domain.ParseCategory(in.Category)
	if err != nil {
		return AppDTO{}, err
	}
	app, err := domain.FileApplication(in.ApplicantID, category, in.Description, in.Contact, in.Anonymous, uc.clock.Now())
	if err != nil {
		return AppDTO{}, err
	}

	err = uc.uow.Do(ctx, func(ctx context.Context, tx Tx) error {
		id, saveErr := tx.Applications().Create(ctx, app)
		if saveErr != nil {
			return saveErr
		}
		app.ID = id
		return tx.Events().Publish(ctx, domain.ApplicationFiled(app))
	})
	if err != nil {
		return AppDTO{}, err
	}
	return toAppDTO(app), nil
}

// --- Use case: TriageApplication ---

// TriageInput — triage isteği.
type TriageInput struct {
	ApplicationID string
	Ongoing       bool
	PhysicalRisk  bool
	HealthImpact  bool
	HasEvidence   bool
	IsManagement  bool
}

// TriageApplication — başvuruyu puanlar.
type TriageApplication struct {
	uow   UnitOfWork
	clock Clock
}

// NewTriageApplication — bağımlılıkları enjekte eder.
func NewTriageApplication(uow UnitOfWork, clock Clock) *TriageApplication {
	return &TriageApplication{uow: uow, clock: clock}
}

// Execute — triage uygular, kaydeder, olay yayınlar.
func (uc *TriageApplication) Execute(ctx context.Context, in TriageInput) (AppDTO, error) {
	var out domain.Application

	err := uc.uow.Do(ctx, func(ctx context.Context, tx Tx) error {
		app, getErr := tx.Applications().Get(ctx, in.ApplicationID)
		if getErr != nil {
			return getErr
		}
		triageErr := app.TriageApplication(domain.TriageInput{
			Ongoing: in.Ongoing, PhysicalRisk: in.PhysicalRisk,
			HealthImpact: in.HealthImpact, HasEvidence: in.HasEvidence,
			IsManagement: in.IsManagement,
		}, uc.clock.Now())
		if triageErr != nil {
			return triageErr
		}
		if updateErr := tx.Applications().Update(ctx, app); updateErr != nil {
			return updateErr
		}
		out = app
		return tx.Events().Publish(ctx, domain.ApplicationTriagedEvent(app))
	})
	if err != nil {
		return AppDTO{}, err
	}
	return toAppDTO(out), nil
}

// --- Use case: ConvertToCase ---

// ConvertInput — vakaya dönüştürme isteği.
type ConvertInput struct {
	ApplicationID string
	Title         string
}

// ConvertToCase — triyaj edilmiş başvurudan vaka açar.
type ConvertToCase struct {
	uow   UnitOfWork
	clock Clock
}

// NewConvertToCase — bağımlılıkları enjekte eder.
func NewConvertToCase(uow UnitOfWork, clock Clock) *ConvertToCase {
	return &ConvertToCase{uow: uow, clock: clock}
}

// Execute — vaka oluşturur ve başvuruyu işaretler.
func (uc *ConvertToCase) Execute(ctx context.Context, in ConvertInput) (CaseDTO, error) {
	var out domain.Case

	err := uc.uow.Do(ctx, func(ctx context.Context, tx Tx) error {
		app, getErr := tx.Applications().Get(ctx, in.ApplicationID)
		if getErr != nil {
			return getErr
		}
		c, openErr := domain.OpenCase(app, in.Title, uc.clock.Now())
		if openErr != nil {
			return openErr
		}
		id, saveErr := tx.Cases().CreateCase(ctx, c)
		if saveErr != nil {
			return saveErr
		}
		c.ID = id
		out = c

		if markErr := app.MarkConverted(); markErr != nil {
			return markErr
		}
		if updateErr := tx.Applications().Update(ctx, app); updateErr != nil {
			return updateErr
		}
		return tx.Events().Publish(ctx, domain.CaseOpened(c))
	})
	if err != nil {
		return CaseDTO{}, err
	}
	return toCaseDTO(out), nil
}

// --- Use case: AssignExpert ---

// AssignInput — atama isteği.
type AssignInput struct {
	CaseID   string
	ExpertID string
	Role     string
}

// AssignExpert — vakaya uzman atar.
type AssignExpert struct {
	uow    UnitOfWork
	lookup ExpertLookup
	clock  Clock
}

// NewAssignExpert — bağımlılıkları enjekte eder.
func NewAssignExpert(uow UnitOfWork, lookup ExpertLookup, clock Clock) *AssignExpert {
	return &AssignExpert{uow: uow, lookup: lookup, clock: clock}
}

// Execute — kuralları denetler, atamayı kaydeder, olay yayınlar.
func (uc *AssignExpert) Execute(ctx context.Context, in AssignInput) (CaseDTO, error) {
	role, err := parseRole(in.Role)
	if err != nil {
		return CaseDTO{}, err
	}
	expert, err := uc.lookup.GetExpert(ctx, in.ExpertID)
	if err != nil {
		return CaseDTO{}, err
	}

	var out domain.Case

	err = uc.uow.Do(ctx, func(ctx context.Context, tx Tx) error {
		c, getErr := tx.Cases().GetCase(ctx, in.CaseID)
		if getErr != nil {
			return getErr
		}
		existing, listErr := tx.Cases().ListAssignments(ctx, in.CaseID)
		if listErr != nil {
			return listErr
		}
		assignment, assignErr := domain.Assign(c, expert, role, existing, uc.clock.Now())
		if assignErr != nil {
			return assignErr
		}
		if _, saveErr := tx.Cases().CreateAssignment(ctx, assignment); saveErr != nil {
			return saveErr
		}
		out = c
		return tx.Events().Publish(ctx, domain.CaseAssigned(c, assignment))
	})
	if err != nil {
		return CaseDTO{}, err
	}
	return toCaseDTO(out), nil
}

// --- Use case: ScheduleAppointment ---

// AppointmentInput — randevu isteği.
type AppointmentInput struct {
	CaseID      string
	ExpertID    string
	StartsAt    time.Time
	DurationMin int
}

// AppointmentDTO — randevu görünümü.
type AppointmentDTO struct {
	ID          string    `json:"id"`
	CaseID      string    `json:"case_id"`
	ExpertID    string    `json:"expert_id"`
	StartsAt    time.Time `json:"starts_at"`
	DurationMin int       `json:"duration_min"`
	Status      string    `json:"status"`
}

// ScheduleAppointment — randevu kurar.
type ScheduleAppointment struct {
	uow    UnitOfWork
	lookup ExpertLookup
	clock  Clock
}

// NewScheduleAppointment — bağımlılıkları enjekte eder.
func NewScheduleAppointment(uow UnitOfWork, lookup ExpertLookup, clock Clock) *ScheduleAppointment {
	return &ScheduleAppointment{uow: uow, lookup: lookup, clock: clock}
}

// Execute — çakışma/geçmiş denetimi yapar, kaydeder, olay yayınlar.
func (uc *ScheduleAppointment) Execute(ctx context.Context, in AppointmentInput) (AppointmentDTO, error) {
	expert, err := uc.lookup.GetExpert(ctx, in.ExpertID)
	if err != nil {
		return AppointmentDTO{}, err
	}

	var out domain.Appointment

	err = uc.uow.Do(ctx, func(ctx context.Context, tx Tx) error {
		if _, getErr := tx.Cases().GetCase(ctx, in.CaseID); getErr != nil {
			return getErr
		}
		existing, listErr := tx.Cases().ListAppointments(ctx, in.ExpertID)
		if listErr != nil {
			return listErr
		}
		appt, schedErr := domain.ScheduleAppointment(
			in.CaseID, expert, in.StartsAt, in.DurationMin, existing, uc.clock.Now())
		if schedErr != nil {
			return schedErr
		}
		id, saveErr := tx.Cases().CreateAppointment(ctx, appt)
		if saveErr != nil {
			return saveErr
		}
		appt.ID = id
		out = appt
		return tx.Events().Publish(ctx, domain.AppointmentScheduled(appt))
	})
	if err != nil {
		return AppointmentDTO{}, err
	}
	return AppointmentDTO{
		ID: out.ID, CaseID: out.CaseID, ExpertID: out.ExpertID,
		StartsAt: out.StartsAt, DurationMin: out.DurationMin, Status: out.Status,
	}, nil
}

// --- Use case: ChangeCaseState ---

// StateInput — durum değişimi.
type StateInput struct {
	CaseID string
	State  string
}

// ChangeCaseState — vaka durumunu değiştirir.
type ChangeCaseState struct {
	uow   UnitOfWork
	clock Clock
}

// NewChangeCaseState — bağımlılıkları enjekte eder.
func NewChangeCaseState(uow UnitOfWork, clock Clock) *ChangeCaseState {
	return &ChangeCaseState{uow: uow, clock: clock}
}

// Execute — geçişi denetler, kaydeder, olay yayınlar.
func (uc *ChangeCaseState) Execute(ctx context.Context, in StateInput) (CaseDTO, error) {
	next := domain.CaseState(in.State)
	var out domain.Case

	err := uc.uow.Do(ctx, func(ctx context.Context, tx Tx) error {
		c, getErr := tx.Cases().GetCase(ctx, in.CaseID)
		if getErr != nil {
			return getErr
		}
		prev := c.State
		if transErr := c.TransitionTo(next, uc.clock.Now()); transErr != nil {
			return transErr
		}
		if updateErr := tx.Cases().UpdateCase(ctx, c); updateErr != nil {
			return updateErr
		}
		out = c
		return tx.Events().Publish(ctx, domain.CaseStateChanged(c, prev))
	})
	if err != nil {
		return CaseDTO{}, err
	}
	return toCaseDTO(out), nil
}

// --- yardımcılar ---

func parseRole(raw string) (domain.AssignmentRole, error) {
	switch domain.AssignmentRole(raw) {
	case domain.RoleExpert, domain.RoleLawyer, domain.RoleTriageOff:
		return domain.AssignmentRole(raw), nil
	default:
		return "", fmt.Errorf("geçersiz rol: %q", raw)
	}
}
