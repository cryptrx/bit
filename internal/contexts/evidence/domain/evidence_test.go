package domain_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/cryptrx/bit/internal/contexts/evidence/domain"
)

var eNow = time.Date(2026, 2, 1, 10, 0, 0, 0, time.UTC)

const (
	validDigest = "8fc44e1a9ca3ce9159d59c5c41a6e4ca77ef58f15fa274905cce8e1c5242b0cf"
	validSHA    = "136a276561a8d257afa8edb57b3bb210e6b7e5c1a8a8e0a7c0bb9a6e1d0a1b2c"
	validSig    = "a1b2c3d4e5f60718293a4b5c6d7e8f90a1b2c3d4e5f60718293a4b5c6d7e8f90a1b2c3d4e5f60718293a4b5c6d7e8f90a1b2c3d4e5f60718293a4b5c6d7e8f90"
	validPub    = "a1b2c3d4e5f60718293a4b5c6d7e8f90a1b2c3d4e5f60718293a4b5c6d7e8f90"
)

func TestNewEvidence_Validation(t *testing.T) {
	t.Parallel()
	// boş dosya adı
	if _, err := domain.NewEvidence("c1", "u1", "  ", "application/pdf", 100, eNow); !errors.Is(err, domain.ErrEmptyFile) {
		t.Fatalf("boş ad: %v", err)
	}
	// boyut 0
	if _, err := domain.NewEvidence("c1", "u1", "a.pdf", "application/pdf", 0, eNow); !errors.Is(err, domain.ErrEmptyFile) {
		t.Fatalf("boyut 0: %v", err)
	}
	// 50MB üstü
	if _, err := domain.NewEvidence("c1", "u1", "a.pdf", "application/pdf", domain.MaxEvidenceBytes+1, eNow); !errors.Is(err, domain.ErrFileTooLarge) {
		t.Fatalf("büyük: %v", err)
	}
	// tür beyaz liste dışı
	if _, err := domain.NewEvidence("c1", "u1", "a.exe", "application/x-msdownload", 100, eNow); !errors.Is(err, domain.ErrUnsupportedType) {
		t.Fatalf("tür: %v", err)
	}
	// geçerli + path traversal temizliği
	e, err := domain.NewEvidence("c1", "u1", "../../etc/passwd.pdf", "application/pdf", 100, eNow)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(e.Filename, "..") || strings.Contains(e.Filename, "/") {
		t.Fatalf("dosya adı temizlenmeli: %q", e.Filename)
	}
	if e.State != domain.EvidenceUploaded {
		t.Fatalf("durum: %s", e.State)
	}
}

func TestEvidence_SealRules(t *testing.T) {
	t.Parallel()
	e, _ := domain.NewEvidence("c1", "u1", "a.pdf", "application/pdf", 100, eNow)

	// mühürsüz doğrulama parametresi alınamaz
	if _, err := e.VerifyParams(); !errors.Is(err, domain.ErrNotSealed) {
		t.Fatalf("mühürsüz: %v", err)
	}
	// geçersiz uzunluklar
	if err := e.Seal("kisa", validSHA, validSig, validPub, eNow); !errors.Is(err, domain.ErrInvalidSeal) {
		t.Fatalf("kısa digest: %v", err)
	}
	// geçerli mühür
	if err := e.Seal(validDigest, validSHA, validSig, validPub, eNow); err != nil {
		t.Fatal(err)
	}
	if e.State != domain.EvidenceSealed || e.SealedAt == nil {
		t.Fatalf("mühür: %+v", e)
	}
	// ikinci mühür reddedilir (immutable)
	if err := e.Seal(validDigest, validSHA, validSig, validPub, eNow); !errors.Is(err, domain.ErrAlreadySealed) {
		t.Fatalf("çift mühür: %v", err)
	}
	// doğrulama parametreleri
	vp, err := e.VerifyParams()
	if err != nil || vp.Signature != validSig || vp.PublicKey != validPub {
		t.Fatalf("verify params: %v %+v", err, vp)
	}
}

func TestCustodyChain(t *testing.T) {
	t.Parallel()
	e1, _ := domain.NewCustodyEntry("ev-1", domain.CustodyUploaded, "u1", "", eNow)
	e2, _ := domain.NewCustodyEntry("ev-1", domain.CustodySealed, "u1", "mühürlendi", eNow.Add(time.Minute))

	if err := domain.VerifyChain([]domain.CustodyEntry{e1, e2}); err != nil {
		t.Fatalf("geçerli zincir: %v", err)
	}
	// ters sıra → bozuk
	if err := domain.VerifyChain([]domain.CustodyEntry{e2, e1}); !errors.Is(err, domain.ErrCustodyBroken) {
		t.Fatalf("ters zincir: %v", err)
	}
	// aktörsüz kayıt
	if _, err := domain.NewCustodyEntry("ev-1", domain.CustodyViewed, "", "", eNow); !errors.Is(err, domain.ErrCustodyBroken) {
		t.Fatalf("aktörsüz: %v", err)
	}
}

func TestEvidenceSealedEvent(t *testing.T) {
	t.Parallel()
	e := domain.EvidenceItem{ID: "ev-1", Digest: validDigest}
	ev := domain.SealedEvent(e)
	if ev.Type != "evidence.EvidenceSealed" || ev.Payload["digest"] != validDigest {
		t.Fatalf("olay: %+v", ev)
	}
}
