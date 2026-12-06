// Package application — legal bağlamının use case'leri ve portları.
package application

import (
	"context"
	"time"

	"github.com/cryptrx/bit/internal/contexts/legal/domain"
	"github.com/cryptrx/bit/internal/platform/events"
)

// Portlar.

// RequestRepository — hukuki talep saklama.
type RequestRepository interface {
	Create(ctx context.Context, r domain.LegalRequest) (string, error)
	Get(ctx context.Context, id string) (domain.LegalRequest, error)
	Update(ctx context.Context, r domain.LegalRequest) error
	ListOpen(ctx context.Context, limit int) ([]domain.LegalRequest, error)
	ListByLawyer(ctx context.Context, lawyerID string) ([]domain.LegalRequest, error)
}

// LawyerLookup — avukat bilgisi (identity bağlamından).
type LawyerLookup interface {
	GetLawyer(ctx context.Context, id string) (domain.Lawyer, error)
}

// Clock — saat.
type Clock interface{ Now() time.Time }

// EventPublisher — outbox.
type EventPublisher = events.Publisher

// Tx — transaction içi depolar.
type Tx interface {
	Requests() RequestRepository
	Events() EventPublisher
}

// UnitOfWork — transaction.
type UnitOfWork interface {
	Do(ctx context.Context, fn func(ctx context.Context, tx Tx) error) error
}

// systemClock — gerçek saat.
type systemClock struct{}

func (systemClock) Now() time.Time { return time.Now().UTC() }

// NewClock — varsayılan.
func NewClock() Clock { return systemClock{} }

// RequestDTO — talep görünümü.
type RequestDTO struct {
	ID        string     `json:"id"`
	CaseID    string     `json:"case_id"`
	Type      string     `json:"type"`
	Summary   string     `json:"summary"`
	Status    string     `json:"status"`
	LawyerID  string     `json:"lawyer_id,omitempty"`
	Deadline  *time.Time `json:"deadline,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
}

func toDTO(r domain.LegalRequest) RequestDTO {
	return RequestDTO{ID: r.ID, CaseID: r.CaseID, Type: string(r.Type), Summary: r.Summary,
		Status: string(r.Status), LawyerID: r.LawyerID, Deadline: r.Deadline, CreatedAt: r.CreatedAt}
}

// --- CreateRequest ---

// CreateInput — talep oluşturma.
type CreateInput struct {
	CaseID      string
	RequesterID string
	Type        string
	Summary     string
	Deadline    *time.Time
}

// CreateRequest — hukuki talep açar.
type CreateRequest struct {
	uow   UnitOfWork
	clock Clock
}

// NewCreateRequest — enjeksiyon.
func NewCreateRequest(uow UnitOfWork, clock Clock) *CreateRequest {
	return &CreateRequest{uow: uow, clock: clock}
}

// Execute — talep oluşturur.
func (uc *CreateRequest) Execute(ctx context.Context, in CreateInput) (RequestDTO, error) {
	reqType, err := domain.ParseRequestType(in.Type)
	if err != nil {
		return RequestDTO{}, err
	}
	req, err := domain.NewRequest(in.CaseID, in.RequesterID, reqType, in.Summary, in.Deadline, uc.clock.Now())
	if err != nil {
		return RequestDTO{}, err
	}
	err = uc.uow.Do(ctx, func(ctx context.Context, tx Tx) error {
		id, createErr := tx.Requests().Create(ctx, req)
		if createErr != nil {
			return createErr
		}
		req.ID = id
		return tx.Events().Publish(ctx, domain.RequestCreated(req))
	})
	if err != nil {
		return RequestDTO{}, err
	}
	return toDTO(req), nil
}

// --- MatchLawyer ---

// MatchInput — eşleştirme.
type MatchInput struct {
	RequestID string
	LawyerID  string
}

// MatchLawyer — avukatla eşleştirir.
type MatchLawyer struct {
	uow    UnitOfWork
	lookup LawyerLookup
	clock  Clock
}

// NewMatchLawyer — enjeksiyon.
func NewMatchLawyer(uow UnitOfWork, lookup LawyerLookup, clock Clock) *MatchLawyer {
	return &MatchLawyer{uow: uow, lookup: lookup, clock: clock}
}

// Execute — uygunluk denetler, eşleştirir.
func (uc *MatchLawyer) Execute(ctx context.Context, in MatchInput) (RequestDTO, error) {
	lawyer, err := uc.lookup.GetLawyer(ctx, in.LawyerID)
	if err != nil {
		return RequestDTO{}, err
	}
	var out domain.LegalRequest
	err = uc.uow.Do(ctx, func(ctx context.Context, tx Tx) error {
		req, getErr := tx.Requests().Get(ctx, in.RequestID)
		if getErr != nil {
			return getErr
		}
		if matchErr := req.Match(lawyer, uc.clock.Now()); matchErr != nil {
			return matchErr
		}
		if updateErr := tx.Requests().Update(ctx, req); updateErr != nil {
			return updateErr
		}
		out = req
		return tx.Events().Publish(ctx, domain.RequestMatched(req))
	})
	if err != nil {
		return RequestDTO{}, err
	}
	return toDTO(out), nil
}

// --- CloseRequest ---

// CloseRequest — talebi kapatır.
type CloseRequest struct {
	uow   UnitOfWork
	clock Clock
}

// NewCloseRequest — enjeksiyon.
func NewCloseRequest(uow UnitOfWork, clock Clock) *CloseRequest {
	return &CloseRequest{uow: uow, clock: clock}
}

// Execute — kapatır.
func (uc *CloseRequest) Execute(ctx context.Context, requestID string) (RequestDTO, error) {
	var out domain.LegalRequest
	err := uc.uow.Do(ctx, func(ctx context.Context, tx Tx) error {
		req, getErr := tx.Requests().Get(ctx, requestID)
		if getErr != nil {
			return getErr
		}
		prev := req.Status
		if closeErr := req.Close(uc.clock.Now()); closeErr != nil {
			return closeErr
		}
		if updateErr := tx.Requests().Update(ctx, req); updateErr != nil {
			return updateErr
		}
		out = req
		ev := domain.RequestClosed(req)
		ev.Payload["from"] = string(prev)
		return tx.Events().Publish(ctx, ev)
	})
	if err != nil {
		return RequestDTO{}, err
	}
	return toDTO(out), nil
}
