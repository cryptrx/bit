package domain

import (
	"strconv"
	"time"

	"github.com/cryptrx/bit/internal/platform/events"
)

// CaseState — vaka yaşam döngüsü.
type CaseState string

// Vaka durumları (yaşam döngüsü).
const (
	CaseOpen            CaseState = "open"
	CaseInProgress      CaseState = "in_progress"
	CaseWaitingOnClient CaseState = "waiting_on_client"
	CaseWaitingOnExpert CaseState = "waiting_on_expert"
	CaseClosed          CaseState = "closed"
)

var caseTransitions = map[CaseState]map[CaseState]bool{
	CaseOpen:            {CaseInProgress: true, CaseWaitingOnClient: true, CaseClosed: true},
	CaseInProgress:      {CaseWaitingOnClient: true, CaseWaitingOnExpert: true, CaseClosed: true},
	CaseWaitingOnClient: {CaseInProgress: true, CaseClosed: true},
	CaseWaitingOnExpert: {CaseInProgress: true, CaseClosed: true},
	CaseClosed:          {}, // kapanmış vaka yeniden açılmaz (yeni vaka açılır)
}

func (s CaseState) canGoTo(next CaseState) bool { return caseTransitions[s][next] }

// Case — vaka aggregate kökü.
type Case struct {
	ID            string
	ApplicationID string
	SubjectID     string // mağdur (kimlik bağlamı)
	Category      Category
	State         CaseState
	Priority      Priority
	Title         string
	OpenedAt      time.Time
	ClosedAt      *time.Time
}

// OpenCase — triyaj edilmiş başvurudan vaka açar.
func OpenCase(app Application, title string, now time.Time) (Case, error) {
	if app.Status != AppTriaged && app.Status != AppAssigned {
		return Case{}, ErrNotTriaged
	}
	c := Case{
		ApplicationID: app.ID,
		SubjectID:     app.ApplicantID,
		Category:      app.Category,
		State:         CaseOpen,
		Priority:      app.Priority,
		Title:         title,
		OpenedAt:      now.UTC(),
	}
	if c.Title == "" {
		c.Title = string(app.Category) + " vakası"
	}
	return c, nil
}

// TransitionTo — durum geçişi (kural denetimli).
func (c *Case) TransitionTo(next CaseState, now time.Time) error {
	if !c.State.canGoTo(next) {
		return ErrInvalidTransition
	}
	c.State = next
	if next == CaseClosed {
		t := now.UTC()
		c.ClosedAt = &t
	}
	return nil
}

// AssignmentRole — atama rolü.
type AssignmentRole string

// Atama rolleri.
const (
	RoleExpert    AssignmentRole = "expert" // psikolog / sosyal çalışmacı
	RoleLawyer    AssignmentRole = "lawyer" // avukat
	RoleTriageOff AssignmentRole = "triage" // triyaj görevlisi
)

// Expert — atanabilir uzman (kimlik bağlamından beslenir; burada yalnız kural için).
type Expert struct {
	ID         string
	Role       AssignmentRole
	Active     bool
	ActiveLoad int // şu anki aktif vaka sayısı
	MaxLoad    int // kapasite (0 → varsayılan)
}

const defaultMaxLoad = 10

// CanAccept — uzman yeni vaka alabilir mi?
func (e Expert) CanAccept() error {
	if !e.Active {
		return ErrExpertInactive
	}
	limit := e.MaxLoad
	if limit <= 0 {
		limit = defaultMaxLoad
	}
	if e.ActiveLoad >= limit {
		return ErrExpertAtCapacity
	}
	return nil
}

// Assignment — vaka-uzman ataması.
type Assignment struct {
	ID         string
	CaseID     string
	ExpertID   string
	Role       AssignmentRole
	AssignedAt time.Time
	EndedAt    *time.Time
}

// Assign — yeni atama üretir (kuralları denetler).
func Assign(c Case, e Expert, role AssignmentRole, existing []Assignment, now time.Time) (Assignment, error) {
	if c.State == CaseClosed {
		return Assignment{}, ErrInvalidTransition
	}
	if err := e.CanAccept(); err != nil {
		return Assignment{}, err
	}
	for _, a := range existing {
		if a.EndedAt == nil && a.Role == role {
			return Assignment{}, ErrAlreadyAssigned
		}
	}
	return Assignment{
		CaseID:     c.ID,
		ExpertID:   e.ID,
		Role:       role,
		AssignedAt: now.UTC(),
	}, nil
}

// Appointment — randevu.
type Appointment struct {
	ID          string
	CaseID      string
	ExpertID    string
	StartsAt    time.Time
	DurationMin int
	Status      string // scheduled | completed | cancelled | no_show
}

// Randevu süresi sınırları (dakika).
const (
	MinAppointmentMinutes = 30
	MaxAppointmentMinutes = 180
)

// ScheduleAppointment — randevu kurallarını uygular.
//
// Kurallar: gelecekte olmalı · 30-180 dk · aynı uzmanın çakışan randevusu olmamalı.
func ScheduleAppointment(caseID string, e Expert, startsAt time.Time, durationMin int, existing []Appointment, now time.Time) (Appointment, error) {
	if durationMin < MinAppointmentMinutes || durationMin > MaxAppointmentMinutes {
		return Appointment{}, ErrAppointmentTooLong
	}
	if !startsAt.After(now.UTC()) {
		return Appointment{}, ErrAppointmentPast
	}
	if err := e.CanAccept(); err != nil {
		return Appointment{}, err
	}

	end := startsAt.Add(time.Duration(durationMin) * time.Minute)
	for _, a := range existing {
		if a.Status == "cancelled" || a.ExpertID != e.ID {
			continue
		}
		aEnd := a.StartsAt.Add(time.Duration(a.DurationMin) * time.Minute)
		if startsAt.Before(aEnd) && a.StartsAt.Before(end) {
			return Appointment{}, ErrAppointmentClash
		}
	}

	return Appointment{
		CaseID:      caseID,
		ExpertID:    e.ID,
		StartsAt:    startsAt.UTC(),
		DurationMin: durationMin,
		Status:      "scheduled",
	}, nil
}

// --- Olaylar ---

// CaseOpened — yeni vaka.
func CaseOpened(c Case) events.Event {
	return events.New("cases.CaseOpened", c.ID, map[string]string{
		"application_id": c.ApplicationID,
		"priority":       string(c.Priority),
	})
}

// CaseAssigned — uzman atandı.
func CaseAssigned(c Case, a Assignment) events.Event {
	return events.New("cases.CaseAssigned", c.ID, map[string]string{
		"expert_id": a.ExpertID,
		"role":      string(a.Role),
	})
}

// CaseStateChanged — durum değişti.
func CaseStateChanged(c Case, from CaseState) events.Event {
	return events.New("cases.CaseStateChanged", c.ID, map[string]string{
		"from": string(from),
		"to":   string(c.State),
	})
}

// AppointmentScheduled — randevu kuruldu.
func AppointmentScheduled(a Appointment) events.Event {
	return events.New("cases.AppointmentScheduled", a.CaseID, map[string]string{
		"expert_id": a.ExpertID,
		"starts_at": a.StartsAt.Format(time.RFC3339),
		"duration":  strconv.Itoa(a.DurationMin),
	})
}
