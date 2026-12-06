// Package application — evidence bağlamının use case'leri ve portları.
package application

import (
	"context"
	"time"

	"github.com/cryptrx/bit/internal/contexts/evidence/domain"
	"github.com/cryptrx/bit/internal/platform/events"
)

// Portlar.

// EvidenceRepository — delil saklama.
type EvidenceRepository interface {
	Create(ctx context.Context, e domain.EvidenceItem) (string, error)
	Get(ctx context.Context, id string) (domain.EvidenceItem, error)
	Update(ctx context.Context, e domain.EvidenceItem) error
	ListByCase(ctx context.Context, caseID string) ([]domain.EvidenceItem, error)
	AddCustody(ctx context.Context, c domain.CustodyEntry) error
	ListCustody(ctx context.Context, evidenceID string) ([]domain.CustodyEntry, error)
}

// Sealer — kriptografik mühürleme portu (Rust bit-anchor adaptörü).
type Sealer interface {
	// Seal — içeriğin digest/sha256/imza/açık anahtarını üretir.
	Seal(ctx context.Context, content []byte) (digest, sha256, signature, publicKey string, err error)
	// Verify — mühür geçerli mi?
	Verify(ctx context.Context, digest, signature, publicKey string) (bool, error)
}

// Clock — saat.
type Clock interface{ Now() time.Time }

// EventPublisher — outbox.
type EventPublisher = events.Publisher

// Tx — transaction içi depolar.
type Tx interface {
	Evidence() EvidenceRepository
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

// --- DTO'lar ---

// EvidenceDTO — delil görünümü.
type EvidenceDTO struct {
	ID          string     `json:"id"`
	CaseID      string     `json:"case_id"`
	Filename    string     `json:"filename"`
	ContentType string     `json:"content_type"`
	Size        int64      `json:"size"`
	State       string     `json:"state"`
	Digest      string     `json:"digest,omitempty"`
	SealedAt    *time.Time `json:"sealed_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
}

func toDTO(e domain.EvidenceItem) EvidenceDTO {
	return EvidenceDTO{ID: e.ID, CaseID: e.CaseID, Filename: e.Filename, ContentType: e.ContentType,
		Size: e.Size, State: string(e.State), Digest: e.Digest, SealedAt: e.SealedAt, CreatedAt: e.CreatedAt}
}

// --- Use case: UploadEvidence ---

// UploadInput — yükleme isteği (içerik bellekte; üretimde S3'e akar).
type UploadInput struct {
	CaseID      string
	UploadedBy  string
	Filename    string
	ContentType string
	Content     []byte
}

// UploadEvidence — delil kaydı + zincir.
type UploadEvidence struct {
	uow   UnitOfWork
	clock Clock
}

// NewUploadEvidence — enjeksiyon.
func NewUploadEvidence(uow UnitOfWork, clock Clock) *UploadEvidence {
	return &UploadEvidence{uow: uow, clock: clock}
}

// Execute — doğrular, kaydeder, zincire yazar.
func (uc *UploadEvidence) Execute(ctx context.Context, in UploadInput) (EvidenceDTO, error) {
	item, err := domain.NewEvidence(in.CaseID, in.UploadedBy, in.Filename, in.ContentType, int64(len(in.Content)), uc.clock.Now())
	if err != nil {
		return EvidenceDTO{}, err
	}
	err = uc.uow.Do(ctx, func(ctx context.Context, tx Tx) error {
		id, createErr := tx.Evidence().Create(ctx, item)
		if createErr != nil {
			return createErr
		}
		item.ID = id
		entry, entryErr := domain.NewCustodyEntry(id, domain.CustodyUploaded, in.UploadedBy, "yüklendi", uc.clock.Now())
		if entryErr != nil {
			return entryErr
		}
		if addErr := tx.Evidence().AddCustody(ctx, entry); addErr != nil {
			return addErr
		}
		return tx.Events().Publish(ctx, domain.UploadedEvent(item))
	})
	if err != nil {
		return EvidenceDTO{}, err
	}
	return toDTO(item), nil
}

// --- Use case: SealEvidence ---

// SealInput — mühürleme isteği.
type SealInput struct {
	EvidenceID string
	ActorID    string
	Content    []byte
}

// SealEvidence — delili mühürler (dış araçla).
type SealEvidence struct {
	uow    UnitOfWork
	sealer Sealer
	clock  Clock
}

// NewSealEvidence — enjeksiyon.
func NewSealEvidence(uow UnitOfWork, sealer Sealer, clock Clock) *SealEvidence {
	return &SealEvidence{uow: uow, sealer: sealer, clock: clock}
}

// Execute — mühürler, kaydeder, zincire yazar.
func (uc *SealEvidence) Execute(ctx context.Context, in SealInput) (EvidenceDTO, error) {
	var out domain.EvidenceItem

	err := uc.uow.Do(ctx, func(ctx context.Context, tx Tx) error {
		item, getErr := tx.Evidence().Get(ctx, in.EvidenceID)
		if getErr != nil {
			return getErr
		}
		if item.State == domain.EvidenceSealed {
			return domain.ErrAlreadySealed
		}
		digest, sha, sig, pub, sealErr := uc.sealer.Seal(ctx, in.Content)
		if sealErr != nil {
			return sealErr
		}
		if applyErr := item.Seal(digest, sha, sig, pub, uc.clock.Now()); applyErr != nil {
			return applyErr
		}
		if updateErr := tx.Evidence().Update(ctx, item); updateErr != nil {
			return updateErr
		}
		entry, entryErr := domain.NewCustodyEntry(item.ID, domain.CustodySealed, in.ActorID, "mühürlendi: "+digest[:12], uc.clock.Now())
		if entryErr != nil {
			return entryErr
		}
		if addErr := tx.Evidence().AddCustody(ctx, entry); addErr != nil {
			return addErr
		}
		out = item
		return tx.Events().Publish(ctx, domain.SealedEvent(item))
	})
	if err != nil {
		return EvidenceDTO{}, err
	}
	return toDTO(out), nil
}

// --- Use case: VerifyEvidence ---

// VerifyEvidence — mührü dış araçla doğrular + zincir bütünlüğü.
type VerifyEvidence struct {
	uow    UnitOfWork
	sealer Sealer
	clock  Clock
}

// NewVerifyEvidence — enjeksiyon.
func NewVerifyEvidence(uow UnitOfWork, sealer Sealer, clock Clock) *VerifyEvidence {
	return &VerifyEvidence{uow: uow, sealer: sealer, clock: clock}
}

// VerifyResult — doğrulama sonucu.
type VerifyResult struct {
	Valid       bool   `json:"valid"`
	ChainIntact bool   `json:"chain_intact"`
	Digest      string `json:"digest"`
}

// Execute — mühür + zincir doğrular, zincire doğrulama kaydı ekler.
func (uc *VerifyEvidence) Execute(ctx context.Context, evidenceID, actorID string) (VerifyResult, error) {
	var res VerifyResult

	err := uc.uow.Do(ctx, func(ctx context.Context, tx Tx) error {
		item, getErr := tx.Evidence().Get(ctx, evidenceID)
		if getErr != nil {
			return getErr
		}
		params, paramErr := item.VerifyParams()
		if paramErr != nil {
			return paramErr
		}
		valid, verifyErr := uc.sealer.Verify(ctx, params.Digest, params.Signature, params.PublicKey)
		if verifyErr != nil {
			return verifyErr
		}
		chain, chainErr := tx.Evidence().ListCustody(ctx, evidenceID)
		if chainErr != nil {
			return chainErr
		}
		chainOK := domain.VerifyChain(chain) == nil
		res = VerifyResult{Valid: valid, ChainIntact: chainOK, Digest: item.Digest}

		entry, entryErr := domain.NewCustodyEntry(evidenceID, domain.CustodyVerified, actorID,
			verifyNote(valid, chainOK), uc.clock.Now())
		if entryErr != nil {
			return entryErr
		}
		return tx.Evidence().AddCustody(ctx, entry)
	})
	return res, err
}

func verifyNote(valid, chain bool) string {
	switch {
	case valid && chain:
		return "geçerli"
	case !valid:
		return "imza geçersiz"
	default:
		return "zincir bozuk"
	}
}
