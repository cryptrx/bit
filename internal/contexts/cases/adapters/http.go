// Package adapters — cases HTTP katmanı (HTMX uyumlu).
package adapters

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/cryptrx/bit/internal/contexts/cases/application"
	"github.com/cryptrx/bit/internal/contexts/cases/domain"
)

// Handler — cases işleyicileri.
type Handler struct {
	file    *application.FileApplication
	triage  *application.TriageApplication
	convert *application.ConvertToCase
	assign  *application.AssignExpert
	sched   *application.ScheduleAppointment
	state   *application.ChangeCaseState
	apps    application.AppRepository
	cases   application.CaseRepository
}

// NewHandler — bağımlılıkları enjekte eder.
func NewHandler(
	file *application.FileApplication,
	triage *application.TriageApplication,
	convert *application.ConvertToCase,
	assign *application.AssignExpert,
	sched *application.ScheduleAppointment,
	state *application.ChangeCaseState,
	apps application.AppRepository,
	cases application.CaseRepository,
) *Handler {
	return &Handler{file: file, triage: triage, convert: convert, assign: assign, sched: sched, state: state, apps: apps, cases: cases}
}

// API yanıt yardımcıları — hata → HTTP durumu eşlemesi.

func statusFor(err error) int {
	switch {
	case errors.Is(err, domain.ErrInvalidCategory),
		errors.Is(err, domain.ErrEmptyDescription),
		errors.Is(err, domain.ErrDescriptionTooLong),
		errors.Is(err, domain.ErrInvalidTransition),
		errors.Is(err, domain.ErrAppointmentPast),
		errors.Is(err, domain.ErrAppointmentTooLong),
		errors.Is(err, domain.ErrAppointmentClash):
		return http.StatusBadRequest
	case errors.Is(err, domain.ErrAlreadyTriaged),
		errors.Is(err, domain.ErrNotTriaged),
		errors.Is(err, domain.ErrAlreadyAssigned),
		errors.Is(err, domain.ErrExpertInactive),
		errors.Is(err, domain.ErrExpertAtCapacity):
		return http.StatusConflict
	default:
		return http.StatusInternalServerError
	}
}

func writeJSON(w http.ResponseWriter, code int, body string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_, _ = w.Write([]byte(body))
}

func errorJSON(w http.ResponseWriter, err error) {
	writeJSON(w, statusFor(err), `{"error":`+strconv.Quote(err.Error())+`}`)
}

// FileApplication — POST /api/cases/applications
func (h *Handler) FileApplication(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		writeJSON(w, http.StatusBadRequest, `{"error":"geçersiz form"}`)
		return
	}
	dto, err := h.file.Execute(r.Context(), application.FileInput{
		ApplicantID: r.PostFormValue("applicant_id"),
		Category:    r.PostFormValue("category"),
		Description: r.PostFormValue("description"),
		Contact:     r.PostFormValue("contact"),
		Anonymous:   r.PostFormValue("anonymous") == "on" || r.PostFormValue("anonymous") == "true",
	})
	if err != nil {
		errorJSON(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, `{"id":"`+dto.ID+`","status":"`+dto.Status+`"}`)
}

// Triage — POST /api/cases/applications/{id}/triage
func (h *Handler) Triage(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		writeJSON(w, http.StatusBadRequest, `{"error":"geçersiz form"}`)
		return
	}
	flag := func(k string) bool {
		v := r.PostFormValue(k)
		return v == "on" || v == "true" || v == "1"
	}
	dto, err := h.triage.Execute(r.Context(), application.TriageInput{
		ApplicationID: r.PathValue("id"),
		Ongoing:       flag("ongoing"),
		PhysicalRisk:  flag("physical_risk"),
		HealthImpact:  flag("health_impact"),
		HasEvidence:   flag("has_evidence"),
		IsManagement:  flag("is_management"),
	})
	if err != nil {
		errorJSON(w, err)
		return
	}
	writeJSON(w, http.StatusOK, `{"id":"`+dto.ID+`","priority":"`+dto.Priority+`","score":`+strconv.Itoa(dto.Score)+`}`)
}

// Convert — POST /api/cases/applications/{id}/convert
func (h *Handler) Convert(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	dto, err := h.convert.Execute(r.Context(), application.ConvertInput{
		ApplicationID: r.PathValue("id"),
		Title:         r.PostFormValue("title"),
	})
	if err != nil {
		errorJSON(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, `{"id":"`+dto.ID+`","state":"`+dto.State+`"}`)
}

// Assign — POST /api/cases/cases/{id}/assign
func (h *Handler) Assign(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	dto, err := h.assign.Execute(r.Context(), application.AssignInput{
		CaseID:   r.PathValue("id"),
		ExpertID: r.PostFormValue("expert_id"),
		Role:     r.PostFormValue("role"),
	})
	if err != nil {
		errorJSON(w, err)
		return
	}
	writeJSON(w, http.StatusOK, `{"id":"`+dto.ID+`","state":"`+dto.State+`"}`)
}

// Schedule — POST /api/cases/cases/{id}/appointments
func (h *Handler) Schedule(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	startsAt, err := time.Parse(time.RFC3339, r.PostFormValue("starts_at"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, `{"error":"starts_at RFC3339 olmalı"}`)
		return
	}
	dur, _ := strconv.Atoi(r.PostFormValue("duration_min"))
	if dur == 0 {
		dur = 60
	}
	dto, err := h.sched.Execute(r.Context(), application.AppointmentInput{
		CaseID:      r.PathValue("id"),
		ExpertID:    r.PostFormValue("expert_id"),
		StartsAt:    startsAt,
		DurationMin: dur,
	})
	if err != nil {
		errorJSON(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, `{"id":"`+dto.ID+`","status":"`+dto.Status+`"}`)
}

// ChangeState — POST /api/cases/cases/{id}/state
func (h *Handler) ChangeState(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	dto, err := h.state.Execute(r.Context(), application.StateInput{
		CaseID: r.PathValue("id"),
		State:  r.PostFormValue("state"),
	})
	if err != nil {
		errorJSON(w, err)
		return
	}
	writeJSON(w, http.StatusOK, `{"id":"`+dto.ID+`","state":"`+dto.State+`"}`)
}
