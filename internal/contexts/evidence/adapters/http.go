// Package adapters — evidence bağlamının HTTP katmanı.
package adapters

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	evapp "github.com/cryptrx/bit/internal/contexts/evidence/application"
	evdom "github.com/cryptrx/bit/internal/contexts/evidence/domain"
)

// EvidenceHandler — delil uçları.
type EvidenceHandler struct {
	upload *evapp.UploadEvidence
	seal   *evapp.SealEvidence
	verify *evapp.VerifyEvidence
	repo   evapp.EvidenceRepository
}

// NewEvidenceHandler — enjeksiyon.
func NewEvidenceHandler(upload *evapp.UploadEvidence, seal *evapp.SealEvidence,
	verify *evapp.VerifyEvidence, repo evapp.EvidenceRepository) *EvidenceHandler {
	return &EvidenceHandler{upload: upload, seal: seal, verify: verify, repo: repo}
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	payload, _ := json.Marshal(map[string]string{"error": msg})
	_, _ = w.Write(payload)
}

func evStatus(err error) int {
	switch {
	case errors.Is(err, evdom.ErrEmptyFile),
		errors.Is(err, evdom.ErrFileTooLarge),
		errors.Is(err, evdom.ErrUnsupportedType),
		errors.Is(err, evdom.ErrInvalidSeal):
		return http.StatusBadRequest
	case errors.Is(err, evdom.ErrAlreadySealed),
		errors.Is(err, evdom.ErrNotSealed):
		return http.StatusConflict
	default:
		return http.StatusInternalServerError
	}
}

// Upload — POST /api/evidence (multipart)
func (h *EvidenceHandler) Upload(w http.ResponseWriter, r *http.Request) {
	const (
		maxMemory = 52 << 20              // bellek eşiği
		maxBody   = maxMemory + (4 << 20) // gövde üst sınırı (G120)
	)
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	//nolint:gosec // G120: gövde yukarıda MaxBytesReader ile sınırlandı
	if err := r.ParseMultipartForm(maxMemory); err != nil {
		writeErr(w, http.StatusBadRequest, "dosya okunamadı")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "file alanı gerekli")
		return
	}
	defer func() { _ = file.Close() }()

	content, err := io.ReadAll(io.LimitReader(file, evdom.MaxEvidenceBytes+1))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "okuma hatası")
		return
	}
	dto, err := h.upload.Execute(r.Context(), evapp.UploadInput{
		CaseID:      r.FormValue("case_id"),
		UploadedBy:  r.FormValue("uploaded_by"),
		Filename:    header.Filename,
		ContentType: header.Header.Get("Content-Type"),
		Content:     content,
	})
	if err != nil {
		writeErr(w, evStatus(err), err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusCreated)
	_, _ = w.Write([]byte(`{"id":"` + dto.ID + `","state":"` + dto.State + `"}`))
}

// Seal — POST /api/evidence/{id}/seal (multipart: içerik yeniden yüklenir)
func (h *EvidenceHandler) Seal(w http.ResponseWriter, r *http.Request) {
	const (
		maxMemory = 52 << 20
		maxBody   = maxMemory + (4 << 20)
	)
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	//nolint:gosec // G120: gövde yukarıda MaxBytesReader ile sınırlandı
	if err := r.ParseMultipartForm(maxMemory); err != nil {
		writeErr(w, http.StatusBadRequest, "dosya okunamadı")
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "file alanı gerekli")
		return
	}
	defer func() { _ = file.Close() }()
	content, err := io.ReadAll(io.LimitReader(file, evdom.MaxEvidenceBytes+1))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "okuma hatası")
		return
	}
	dto, err := h.seal.Execute(r.Context(), evapp.SealInput{
		EvidenceID: r.PathValue("id"), ActorID: r.FormValue("actor_id"), Content: content,
	})
	if err != nil {
		writeErr(w, evStatus(err), err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = w.Write([]byte(`{"id":"` + dto.ID + `","state":"` + dto.State + `","digest":"` + dto.Digest + `"}`))
}

// Verify — POST /api/evidence/{id}/verify
func (h *EvidenceHandler) Verify(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	res, err := h.verify.Execute(r.Context(), r.PathValue("id"), r.PostFormValue("actor_id"))
	if err != nil {
		writeErr(w, evStatus(err), err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	valid, chain := "false", "false"
	if res.Valid {
		valid = "true"
	}
	if res.ChainIntact {
		chain = "true"
	}
	_, _ = w.Write([]byte(`{"valid":` + valid + `,"chain_intact":` + chain + `}`))
}
