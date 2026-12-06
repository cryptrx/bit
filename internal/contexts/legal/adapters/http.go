// Package adapters — legal HTTP katmanı.
package adapters

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/cryptrx/bit/internal/contexts/legal/application"
	"github.com/cryptrx/bit/internal/contexts/legal/domain"
)

// Handler — legal uçları.
type Handler struct {
	create  *application.CreateRequest
	match   *application.MatchLawyer
	closeUC *application.CloseRequest
	reqs    application.RequestRepository
}

// NewHandler — enjeksiyon.
func NewHandler(create *application.CreateRequest, match *application.MatchLawyer,
	closeUC *application.CloseRequest, reqs application.RequestRepository) *Handler {
	return &Handler{create: create, match: match, closeUC: closeUC, reqs: reqs}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func statusFor(err error) int {
	switch {
	case errors.Is(err, domain.ErrInvalidRequestType),
		errors.Is(err, domain.ErrEmptySummary),
		errors.Is(err, domain.ErrDeadlineInPast):
		return http.StatusBadRequest
	case errors.Is(err, domain.ErrAlreadyClosed),
		errors.Is(err, domain.ErrInvalidStatus),
		errors.Is(err, domain.ErrLawyerNotEligible):
		return http.StatusConflict
	default:
		return http.StatusInternalServerError
	}
}

func parseForm(w http.ResponseWriter, r *http.Request) error {
	const maxBody = 1 << 20
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	return r.ParseForm()
}

// Create — POST /api/legal/requests
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	if err := parseForm(w, r); err != nil {
		writeErr(w, http.StatusBadRequest, "geçersiz form")
		return
	}
	var deadline *time.Time
	if v := r.PostFormValue("deadline"); v != "" {
		t, parseErr := time.Parse(time.RFC3339, v)
		if parseErr != nil {
			writeErr(w, http.StatusBadRequest, "deadline RFC3339 olmalı")
			return
		}
		deadline = &t
	}
	dto, err := h.create.Execute(r.Context(), application.CreateInput{
		CaseID:      r.PostFormValue("case_id"),
		RequesterID: r.PostFormValue("requester_id"),
		Type:        r.PostFormValue("type"),
		Summary:     r.PostFormValue("summary"),
		Deadline:    deadline,
	})
	if err != nil {
		writeErr(w, statusFor(err), err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, dto)
}

// Match — POST /api/legal/requests/{id}/match
func (h *Handler) Match(w http.ResponseWriter, r *http.Request) {
	if err := parseForm(w, r); err != nil {
		writeErr(w, http.StatusBadRequest, "geçersiz form")
		return
	}
	dto, err := h.match.Execute(r.Context(), application.MatchInput{
		RequestID: r.PathValue("id"), LawyerID: r.PostFormValue("lawyer_id"),
	})
	if err != nil {
		writeErr(w, statusFor(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, dto)
}

// Close — POST /api/legal/requests/{id}/close
func (h *Handler) Close(w http.ResponseWriter, r *http.Request) {
	dto, err := h.closeUC.Execute(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, statusFor(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, dto)
}

// List — GET /api/legal/requests
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	reqs, err := h.reqs.ListOpen(r.Context(), 50)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]application.RequestDTO, 0, len(reqs))
	for _, req := range reqs {
		out = append(out, application.RequestDTO{
			ID: req.ID, CaseID: req.CaseID, Type: string(req.Type), Summary: req.Summary,
			Status: string(req.Status), LawyerID: req.LawyerID, Deadline: req.Deadline, CreatedAt: req.CreatedAt,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"count": len(out), "items": out})
}
