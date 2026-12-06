// Package adapters — comms + evidence HTTP katmanı.
package adapters

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	commsapp "github.com/cryptrx/bit/internal/contexts/comms/application"
	commsdom "github.com/cryptrx/bit/internal/contexts/comms/domain"
)

// Handler — comms + evidence uçları.
type Handler struct {
	openThread *commsapp.OpenThread
	send       *commsapp.SendMessage
	listMsgs   *commsapp.ListMessages
	closeTh    *commsapp.CloseThread
	threads    commsapp.ThreadRepository
}

// NewHandler — enjeksiyon.
func NewHandler(
	openThread *commsapp.OpenThread,
	send *commsapp.SendMessage,
	listMsgs *commsapp.ListMessages,
	closeTh *commsapp.CloseThread,
	threads commsapp.ThreadRepository,
) *Handler {
	return &Handler{openThread: openThread, send: send, listMsgs: listMsgs, closeTh: closeTh, threads: threads}
}

// parseLimitedForm — istek gövdesini 1 MB ile sınırlar (G120).
func parseLimitedForm(w http.ResponseWriter, r *http.Request) error {
	const maxBody = 1 << 20 // 1 MB
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	return r.ParseForm()
}

func commsStatus(err error) int {
	switch {
	case errors.Is(err, commsdom.ErrNotParticipant):
		return http.StatusForbidden
	case errors.Is(err, commsdom.ErrThreadClosed),
		errors.Is(err, commsdom.ErrAlreadyClosed):
		return http.StatusConflict
	case errors.Is(err, commsdom.ErrEmptyMessage),
		errors.Is(err, commsdom.ErrMessageTooLong),
		errors.Is(err, commsdom.ErrInvalidThreadKind),
		errors.Is(err, commsdom.ErrNoParticipants):
		return http.StatusBadRequest
	default:
		return http.StatusInternalServerError
	}
}

// writeErr — hata yanıtı (JSON.stringify eşdeğeri kaçış ile).
func writeErr(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	payload, _ := json.Marshal(map[string]string{"error": msg}) // XSS-güvenli kaçış
	_, _ = w.Write(payload)
}

// OpenThread — POST /api/comms/threads
func (h *Handler) OpenThread(w http.ResponseWriter, r *http.Request) {
	if err := parseLimitedForm(w, r); err != nil {
		writeErr(w, http.StatusBadRequest, "geçersiz form")
		return
	}
	participants := map[string]string{}
	for _, p := range r.PostForm["participant_id"] {
		participants[p] = "member"
	}
	// roller: participant_role[] eşlenik dizi
	roles := r.PostForm["participant_role"]
	ids := r.PostForm["participant_id"]
	for i, id := range ids {
		if i < len(roles) && roles[i] != "" {
			participants[id] = roles[i]
		}
	}
	dto, err := h.openThread.Execute(r.Context(), commsapp.OpenInput{
		CaseID: r.PostFormValue("case_id"), Kind: r.PostFormValue("kind"), Participants: participants,
	})
	if err != nil {
		writeErr(w, commsStatus(err), err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusCreated)
	_, _ = w.Write([]byte(`{"id":"` + dto.ID + `"}`))
}

// SendMessage — POST /api/comms/threads/{id}/messages
func (h *Handler) SendMessage(w http.ResponseWriter, r *http.Request) {
	if err := parseLimitedForm(w, r); err != nil {
		writeErr(w, http.StatusBadRequest, "geçersiz form")
		return
	}
	dto, err := h.send.Execute(r.Context(), commsapp.SendInput{
		ThreadID: r.PathValue("id"), SenderID: r.PostFormValue("sender_id"), Body: r.PostFormValue("body"),
	})
	if err != nil {
		writeErr(w, commsStatus(err), err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusCreated)
	_, _ = w.Write([]byte(`{"id":"` + dto.ID + `"}`))
}

// ListMessages — GET /api/comms/threads/{id}/messages?user_id=...
func (h *Handler) ListMessages(w http.ResponseWriter, r *http.Request) {
	msgs, err := h.listMsgs.Execute(r.Context(), r.PathValue("id"), r.URL.Query().Get("user_id"), 200)
	if err != nil {
		writeErr(w, commsStatus(err), err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = w.Write([]byte(`{"count":` + strconv.Itoa(len(msgs)) + `}`))
}

// CloseThread — POST /api/comms/threads/{id}/close
func (h *Handler) CloseThread(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	dto, err := h.closeTh.Execute(r.Context(), r.PathValue("id"), r.PostFormValue("user_id"))
	if err != nil {
		writeErr(w, commsStatus(err), err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = w.Write([]byte(`{"id":"` + dto.ID + `","state":"` + dto.State + `"}`))
}
