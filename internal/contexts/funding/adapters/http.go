// Package adapters — legal + funding HTTP katmanı.
package adapters

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/cryptrx/bit/internal/contexts/funding/application"
	"github.com/cryptrx/bit/internal/contexts/funding/domain"
	"github.com/cryptrx/bit/internal/platform/receipt"
)

// Handler — funding uçları.
type Handler struct {
	create *application.CreateCampaign
	donate *application.Donate
	refund *application.RefundDonation
	camps  application.CampaignRepository
	dons   application.DonationRepository
}

// SetDonationRepo — makbuz için bağış deposu (opsiyonel bağımlılık).
func (h *Handler) SetDonationRepo(repo application.DonationRepository) *Handler {
	h.dons = repo
	return h
}

// NewHandler — enjeksiyon.
func NewHandler(create *application.CreateCampaign, donate *application.Donate,
	refund *application.RefundDonation, camps application.CampaignRepository) *Handler {
	return &Handler{create: create, donate: donate, refund: refund, camps: camps}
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
	case errors.Is(err, domain.ErrInvalidAmount),
		errors.Is(err, domain.ErrGoalNotPositive),
		errors.Is(err, domain.ErrInvalidCampaignState):
		return http.StatusBadRequest
	case errors.Is(err, domain.ErrCampaignNotActive),
		errors.Is(err, domain.ErrDonationExists),
		errors.Is(err, domain.ErrRefundExceedsAmount):
		return http.StatusConflict
	default:
		return http.StatusInternalServerError
	}
}

// CreateCampaign — POST /api/funding/campaigns
func (h *Handler) CreateCampaign(w http.ResponseWriter, r *http.Request) {
	if err := parseForm(w, r); err != nil {
		writeErr(w, http.StatusBadRequest, "geçersiz form")
		return
	}
	goal, err := strconv.ParseInt(r.PostFormValue("goal_minor"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "goal_minor sayı olmalı")
		return
	}
	var endsAt *time.Time
	if v := r.PostFormValue("ends_at"); v != "" {
		t, parseErr := time.Parse(time.RFC3339, v)
		if parseErr != nil {
			writeErr(w, http.StatusBadRequest, "ends_at RFC3339 olmalı")
			return
		}
		endsAt = &t
	}
	dto, err := h.create.Execute(r.Context(), application.CampaignInput{
		Slug: r.PostFormValue("slug"), Title: r.PostFormValue("title"),
		GoalMinor: goal, EndsAt: endsAt, Activate: r.PostFormValue("activate") == "1",
	})
	if err != nil {
		writeErr(w, statusFor(err), err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, dto)
}

// Donate — POST /api/funding/campaigns/{slug}/donations
func (h *Handler) Donate(w http.ResponseWriter, r *http.Request) {
	if err := parseForm(w, r); err != nil {
		writeErr(w, http.StatusBadRequest, "geçersiz form")
		return
	}
	amount, err := strconv.ParseInt(r.PostFormValue("amount_minor"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "amount_minor sayı olmalı")
		return
	}
	dto, err := h.donate.Execute(r.Context(), application.DonateInput{
		CampaignSlug: r.PathValue("slug"),
		DonorID:      r.PostFormValue("donor_id"),
		Anonymous:    r.PostFormValue("anonymous") == "1",
		AmountMinor:  amount,
		Currency:     r.PostFormValue("currency"),
		ProviderRef:  r.PostFormValue("provider_ref"),
	})
	if err != nil {
		writeErr(w, statusFor(err), err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, dto)
}

// Refund — POST /api/funding/donations/{id}/refund
func (h *Handler) Refund(w http.ResponseWriter, r *http.Request) {
	if err := parseForm(w, r); err != nil {
		writeErr(w, http.StatusBadRequest, "geçersiz form")
		return
	}
	amount, err := strconv.ParseInt(r.PostFormValue("amount_minor"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "amount_minor sayı olmalı")
		return
	}
	dto, err := h.refund.Execute(r.Context(), application.RefundInput{
		DonationID: r.PathValue("id"), AmountMinor: amount,
	})
	if err != nil {
		writeErr(w, statusFor(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, dto)
}

// ListCampaigns — GET /api/funding/campaigns
func (h *Handler) ListCampaigns(w http.ResponseWriter, r *http.Request) {
	camps, err := h.camps.ListActive(r.Context(), 20)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]application.CampaignDTO, 0, len(camps))
	for _, c := range camps {
		out = append(out, application.CampaignDTO{
			ID: c.ID, Slug: c.Slug, Title: c.Title, GoalMinor: c.GoalMinor,
			RaisedMinor: c.RaisedMinor, Progress: c.ProgressPercent(), State: string(c.State),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"count": len(out), "items": out})
}

// Receipt — GET /api/funding/donations/{id}/receipt (PDF makbuz)
func (h *Handler) Receipt(w http.ResponseWriter, r *http.Request) {
	if h.dons == nil {
		writeErr(w, http.StatusNotImplemented, "makbuz deposu yapılandırılmadı")
		return
	}
	d, err := h.dons.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "bağış bulunamadı")
		return
	}
	if d.Status != domain.DonationSucceeded && d.Status != domain.DonationRefunded {
		writeErr(w, http.StatusConflict, "yalnız tamamlanmış bağış için makbuz")
		return
	}

	// kampanya adı
	campaignName := d.CampaignID
	if camp, getErr := h.camps.Get(r.Context(), d.CampaignID); getErr == nil {
		campaignName = camp.Title
	}

	receiptNo := "RCP-" + d.ID
	if len(receiptNo) > 20 {
		receiptNo = receiptNo[:20]
	}

	pdf := receipt.PDF(receipt.Donation{
		ReceiptNo:   receiptNo,
		Campaign:    campaignName,
		AmountMinor: d.AmountMinor,
		Currency:    d.Currency,
		DonorName:   d.DonorID,
		Anonymous:   d.Anonymous,
		ProviderRef: d.ProviderRef,
		CreatedAt:   d.CreatedAt,
	})

	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `attachment; filename="makbuz-`+receiptNo+`.pdf"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(pdf)
}

func parseForm(w http.ResponseWriter, r *http.Request) error {
	const maxBody = 1 << 20
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	return r.ParseForm()
}
