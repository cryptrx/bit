// Package domain — evidence bağlamının çekirdek kuralları.
// Delil kasası: yükle → mühürle (hash + imza) → zincir kaydı. Sadece EKLEME.
package domain

import (
	"errors"
	"path/filepath"
	"strings"
	"time"

	"github.com/cryptrx/bit/internal/platform/events"
)

// Domain hataları.
var (
	ErrEmptyFile       = errors.New("dosya boş olamaz")
	ErrFileTooLarge    = errors.New("dosya 50 MB sınırını aşıyor")
	ErrUnsupportedType = errors.New("desteklenmeyen dosya türü")
	ErrAlreadySealed   = errors.New("delil zaten mühürlenmiş")
	ErrNotSealed       = errors.New("delil mühürlenmemiş")
	ErrInvalidSeal     = errors.New("geçersiz mühür bilgisi")
	ErrCustodyBroken   = errors.New("delil zinciri bozuk")
)

// MaxEvidenceBytes — 50 MB.
const MaxEvidenceBytes int64 = 50 * 1024 * 1024

// allowedTypes — kabul edilen MIME türleri (beyaz liste).
var allowedTypes = map[string]bool{
	"application/pdf": true,
	"image/jpeg":      true,
	"image/png":       true,
	"image/webp":      true,
	"text/plain":      true,
	"audio/mpeg":      true,
	"audio/wav":       true,
	"video/mp4":       true,
	"application/vnd.openxmlformats-officedocument.wordprocessingml.document": true,
}

// EvidenceState — delil durumu.
type EvidenceState string

// Delil durumları.
const (
	EvidenceUploaded EvidenceState = "uploaded"
	EvidenceSealed   EvidenceState = "sealed"
)

// EvidenceItem — delil aggregate kökü.
type EvidenceItem struct {
	ID          string
	CaseID      string
	UploadedBy  string
	Filename    string
	ContentType string
	Size        int64
	State       EvidenceState
	Digest      string // blake3
	SHA256      string
	Signature   string // ed25519 hex
	PublicKey   string
	SealedAt    *time.Time
	CreatedAt   time.Time
}

// NewEvidence — yeni delil kaydı (henüz mühürsüz).
func NewEvidence(caseID, uploadedBy, filename, contentType string, size int64, now time.Time) (EvidenceItem, error) {
	name := strings.TrimSpace(filepath.Base(filename))
	if name == "" || name == "." || size <= 0 {
		return EvidenceItem{}, ErrEmptyFile
	}
	if size > MaxEvidenceBytes {
		return EvidenceItem{}, ErrFileTooLarge
	}
	ct := strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0]))
	if !allowedTypes[ct] {
		return EvidenceItem{}, ErrUnsupportedType
	}
	return EvidenceItem{
		CaseID:      caseID,
		UploadedBy:  uploadedBy,
		Filename:    name,
		ContentType: ct,
		Size:        size,
		State:       EvidenceUploaded,
		CreatedAt:   now.UTC(),
	}, nil
}

// Seal — mühür bilgisini uygular (tek sefer).
//
// `signature` ve `publicKey` dış araçtan (bit-anchor) gelir; burada yalnız
// biçim ve tekillik denetlenir. Kriptografik doğrulama verify akışındadır.
func (e *EvidenceItem) Seal(digest, sha256, signature, publicKey string, now time.Time) error {
	if e.State == EvidenceSealed {
		return ErrAlreadySealed
	}
	if len(digest) != 64 || len(signature) != 128 || len(publicKey) != 64 || len(sha256) != 64 {
		return ErrInvalidSeal
	}
	e.Digest, e.SHA256 = digest, sha256
	e.Signature, e.PublicKey = signature, publicKey
	e.State = EvidenceSealed
	sealed := now.UTC()
	e.SealedAt = &sealed
	return nil
}

// VerifyCommand — doğrulama için dış araca verilecek parametreler.
type VerifyCommand struct {
	Digest    string
	Signature string
	PublicKey string
}

// VerifyParams — mühür doğrulaması için gerekli veriler.
func (e EvidenceItem) VerifyParams() (VerifyCommand, error) {
	if e.State != EvidenceSealed {
		return VerifyCommand{}, ErrNotSealed
	}
	return VerifyCommand{Digest: e.Digest, Signature: e.Signature, PublicKey: e.PublicKey}, nil
}

// CustodyAction — zincir eylemi.
type CustodyAction string

// Zincir eylemleri.
const (
	CustodyUploaded CustodyAction = "uploaded"
	CustodySealed   CustodyAction = "sealed"
	CustodyViewed   CustodyAction = "viewed"
	CustodyExported CustodyAction = "exported"
	CustodyVerified CustodyAction = "verified"
)

// CustodyEntry — değişmez zincir kaydı.
type CustodyEntry struct {
	ID         string
	EvidenceID string
	Action     CustodyAction
	ActorID    string
	At         time.Time
	Note       string
}

// NewCustodyEntry — zincire kayıt ekler.
func NewCustodyEntry(evidenceID string, action CustodyAction, actorID, note string, now time.Time) (CustodyEntry, error) {
	if evidenceID == "" {
		return CustodyEntry{}, ErrCustodyBroken
	}
	if actorID == "" {
		return CustodyEntry{}, ErrCustodyBroken
	}
	return CustodyEntry{
		EvidenceID: evidenceID,
		Action:     action,
		ActorID:    actorID,
		At:         now.UTC(),
		Note:       strings.TrimSpace(note),
	}, nil
}

// VerifyChain — zincir bütünlüğü: ardışık zaman damgaları artan olmalı.
func VerifyChain(entries []CustodyEntry) error {
	for i := 1; i < len(entries); i++ {
		if entries[i].At.Before(entries[i-1].At) {
			return ErrCustodyBroken
		}
	}
	return nil
}

// --- Olaylar ---

// UploadedEvent — delil yüklendi olayı.
func UploadedEvent(e EvidenceItem) events.Event {
	return events.New("evidence.EvidenceUploaded", e.ID, map[string]string{
		"case_id": e.CaseID,
		"size":    i64toa(e.Size),
	})
}

// SealedEvent — delil mühürlendi olayı.
func SealedEvent(e EvidenceItem) events.Event {
	return events.New("evidence.EvidenceSealed", e.ID, map[string]string{
		"digest": e.Digest,
	})
}

func i64toa(n int64) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
