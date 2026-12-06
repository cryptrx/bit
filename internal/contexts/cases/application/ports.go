// Package application — cases bağlamının use case'leri ve portları.
// Bağımlılık: domain + paylaşılan çekirdek (events) + stdlib. Adapter importu YASAK.
package application

import (
	"context"
	"time"

	"github.com/cryptrx/bit/internal/contexts/cases/domain"
	"github.com/cryptrx/bit/internal/platform/events"
)

// --- Portlar (Dependency Inversion) ---

// AppRepository — başvuru saklama.
type AppRepository interface {
	Create(ctx context.Context, a domain.Application) (string, error)
	Get(ctx context.Context, id string) (domain.Application, error)
	Update(ctx context.Context, a domain.Application) error
	List(ctx context.Context, status string, limit, offset int) ([]domain.Application, error)
}

// CaseRepository — vaka, atama ve randevu saklama.
type CaseRepository interface {
	CreateCase(ctx context.Context, c domain.Case) (string, error)
	GetCase(ctx context.Context, id string) (domain.Case, error)
	UpdateCase(ctx context.Context, c domain.Case) error
	ListCases(ctx context.Context, state string, limit, offset int) ([]domain.Case, error)
	ListAssignments(ctx context.Context, caseID string) ([]domain.Assignment, error)
	CreateAssignment(ctx context.Context, a domain.Assignment) (string, error)
	ListAppointments(ctx context.Context, expertID string) ([]domain.Appointment, error)
	CreateAppointment(ctx context.Context, a domain.Appointment) (string, error)
}

// ExpertLookup — uzman bilgisi (identity bağlamından; port ile ayrık tutulur).
type ExpertLookup interface {
	GetExpert(ctx context.Context, expertID string) (domain.Expert, error)
}

// Clock — test edilebilir zaman kaynağı.
type Clock interface {
	Now() time.Time
}

// EventPublisher — outbox portu (paylaşılan çekirdek).
type EventPublisher = events.Publisher

// Tx — transaction içinde erişilebilen depolar.
type Tx interface {
	Applications() AppRepository
	Cases() CaseRepository
	Events() EventPublisher
}

// UnitOfWork — use case başına tek transaction.
type UnitOfWork interface {
	Do(ctx context.Context, fn func(ctx context.Context, tx Tx) error) error
}
