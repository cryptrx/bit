// Package domain — legal bağlamının çekirdek kuralları.
// Hukuki talep, avukat uygunluğu, süre takibi (zamanaşımı).
package domain

import (
	"errors"
	"strings"
	"time"

	"github.com/cryptrx/bit/internal/platform/events"
)

// Domain hataları.
var (
	ErrInvalidRequestType = errors.New("geçersiz hukuki talep türü")
	ErrEmptySummary       = errors.New("özet boş olamaz")
	ErrDeadlineInPast     = errors.New("süre geçmişte olamaz")
	ErrAlreadyClosed      = errors.New("talep zaten kapatılmış")
	ErrLawyerNotEligible  = errors.New("avukat bu talebi kabul edemez")
	ErrInvalidStatus      = errors.New("geçersiz talep durumu")
)

// RequestType — hukuki talep türü.
type RequestType string

// Talep türleri.
const (
	TypeWrongfulTermination RequestType = "wrongful_termination" // işten çıkarma
	TypeCompensation        RequestType = "compensation"         // tazminat
	TypeWorkplaceClaim      RequestType = "workplace_claim"      // işyeri talebi
	TypeCriminalComplaint   RequestType = "criminal_complaint"   // suç duyurusu
	TypeAdvisory            RequestType = "advisory"             // danışmanlık
)

// ParseRequestType — metinden tür.
func ParseRequestType(raw string) (RequestType, error) {
	t := RequestType(strings.ToLower(strings.TrimSpace(raw)))
	switch t {
	case TypeWrongfulTermination, TypeCompensation, TypeWorkplaceClaim, TypeCriminalComplaint, TypeAdvisory:
		return t, nil
	default:
		return "", ErrInvalidRequestType
	}
}

// Status — talep durumu.
type Status string

// Talep durumları.
const (
	StatusOpen    Status = "open"
	StatusMatched Status = "matched"
	StatusActive  Status = "active"
	StatusClosed  Status = "closed"
)

var legalTransitions = map[Status]map[Status]bool{
	StatusOpen:    {StatusMatched: true, StatusClosed: true},
	StatusMatched: {StatusActive: true, StatusClosed: true},
	StatusActive:  {StatusClosed: true},
	StatusClosed:  {},
}

func (s Status) canGoTo(next Status) bool { return legalTransitions[s][next] }

// LegalRequest — hukuki talep aggregate kökü.
type LegalRequest struct {
	ID          string
	CaseID      string
	RequesterID string
	Type        RequestType
	Summary     string
	Status      Status
	LawyerID    string
	Deadline    *time.Time // zamanaşımı / başvuru süresi
	CreatedAt   time.Time
	ClosedAt    *time.Time
}

// MaxSummary — özet sınırı.
const MaxSummary = 2000

// NewRequest — yeni talep (doğrulanmış).
func NewRequest(caseID, requesterID string, reqType RequestType, summary string, deadline *time.Time, now time.Time) (LegalRequest, error) {
	trimmed := strings.TrimSpace(summary)
	if trimmed == "" {
		return LegalRequest{}, ErrEmptySummary
	}
	if len(trimmed) > MaxSummary {
		trimmed = trimmed[:MaxSummary]
	}
	if deadline != nil && !deadline.After(now) {
		return LegalRequest{}, ErrDeadlineInPast
	}
	r := LegalRequest{
		CaseID:      caseID,
		RequesterID: requesterID,
		Type:        reqType,
		Summary:     trimmed,
		Status:      StatusOpen,
		CreatedAt:   now.UTC(),
	}
	if deadline != nil {
		d := deadline.UTC()
		r.Deadline = &d
	}
	return r, nil
}

// Lawyer — avukat uygunluğu (identity bağlamından beslenir).
type Lawyer struct {
	ID          string
	Active      bool
	Specialties []RequestType
	ActiveCases int
	MaxCases    int
	Verified    bool
}

const defaultLawyerMax = 12

// CanTake — avukat bu tür talebi alabilir mi?
func (l Lawyer) CanTake(t RequestType) error {
	if !l.Active || !l.Verified {
		return ErrLawyerNotEligible
	}
	limit := l.MaxCases
	if limit <= 0 {
		limit = defaultLawyerMax
	}
	if l.ActiveCases >= limit {
		return ErrLawyerNotEligible
	}
	if len(l.Specialties) == 0 {
		return nil // genel yetkinlik
	}
	for _, s := range l.Specialties {
		if s == t {
			return nil
		}
	}
	return ErrLawyerNotEligible
}

// Match — avukatla eşleştir.
func (r *LegalRequest) Match(l Lawyer, now time.Time) error {
	if r.Status != StatusOpen {
		return ErrInvalidStatus
	}
	if err := l.CanTake(r.Type); err != nil {
		return err
	}
	if !r.Status.canGoTo(StatusMatched) {
		return ErrInvalidStatus
	}
	r.LawyerID = l.ID
	r.Status = StatusMatched
	return nil
}

// Activate — talep aktif (avukat çalışmaya başladı).
func (r *LegalRequest) Activate() error {
	if !r.Status.canGoTo(StatusActive) {
		return ErrInvalidStatus
	}
	r.Status = StatusActive
	return nil
}

// Close — talebi kapat.
func (r *LegalRequest) Close(now time.Time) error {
	if r.Status == StatusClosed {
		return ErrAlreadyClosed
	}
	if !r.Status.canGoTo(StatusClosed) {
		return ErrInvalidStatus
	}
	r.Status = StatusClosed
	t := now.UTC()
	r.ClosedAt = &t
	return nil
}

// DeadlineSoon — süre yaklaşıyor mu? (30 gün)
func (r LegalRequest) DeadlineSoon(now time.Time) bool {
	if r.Deadline == nil || r.Status == StatusClosed {
		return false
	}
	return r.Deadline.Sub(now) <= 30*24*time.Hour
}

// --- Olaylar ---

// RequestCreated — talep oluşturuldu.
func RequestCreated(r LegalRequest) events.Event {
	return events.New("legal.RequestCreated", r.ID, map[string]string{
		"case_id": r.CaseID,
		"type":    string(r.Type),
	})
}

// RequestMatched — avukat atandı.
func RequestMatched(r LegalRequest) events.Event {
	return events.New("legal.RequestMatched", r.ID, map[string]string{
		"lawyer_id": r.LawyerID,
	})
}

// RequestClosed — talep kapandı.
func RequestClosed(r LegalRequest) events.Event {
	return events.New("legal.RequestClosed", r.ID, map[string]string{
		"from": string(r.Status),
	})
}
