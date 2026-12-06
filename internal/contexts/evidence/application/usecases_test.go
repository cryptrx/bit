package application_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/cryptrx/bit/internal/contexts/evidence/application"
	"github.com/cryptrx/bit/internal/contexts/evidence/domain"
	"github.com/cryptrx/bit/internal/platform/events"
)

// fakes
type memRepo struct {
	items   map[string]domain.EvidenceItem
	custody map[string][]domain.CustodyEntry
	nextID  int
}

func newRepo() *memRepo {
	return &memRepo{items: map[string]domain.EvidenceItem{}, custody: map[string][]domain.CustodyEntry{}, nextID: 1}
}

func (r *memRepo) Create(_ context.Context, e domain.EvidenceItem) (string, error) {
	id := "ev-" + itoa(r.nextID)
	r.nextID++
	e.ID = id
	r.items[id] = e
	return id, nil
}

func (r *memRepo) Get(_ context.Context, id string) (domain.EvidenceItem, error) {
	e, ok := r.items[id]
	if !ok {
		return domain.EvidenceItem{}, errors.New("bulunamadı")
	}
	return e, nil
}

func (r *memRepo) Update(_ context.Context, e domain.EvidenceItem) error {
	r.items[e.ID] = e
	return nil
}

func (r *memRepo) ListByCase(_ context.Context, caseID string) ([]domain.EvidenceItem, error) {
	var out []domain.EvidenceItem
	for _, e := range r.items {
		if e.CaseID == caseID {
			out = append(out, e)
		}
	}
	return out, nil
}

func (r *memRepo) AddCustody(_ context.Context, c domain.CustodyEntry) error {
	r.custody[c.EvidenceID] = append(r.custody[c.EvidenceID], c)
	return nil
}

func (r *memRepo) ListCustody(_ context.Context, id string) ([]domain.CustodyEntry, error) {
	return r.custody[id], nil
}

type memEv struct{ got []events.Event }

func (e *memEv) Publish(_ context.Context, evs ...events.Event) error {
	e.got = append(e.got, evs...)
	return nil
}

type memTx struct {
	r  application.EvidenceRepository
	ev application.EventPublisher
}

func (x memTx) Evidence() application.EvidenceRepository { return x.r }
func (x memTx) Events() application.EventPublisher       { return x.ev }

type memUoW struct{ tx application.Tx }

func (u memUoW) Do(ctx context.Context, fn func(context.Context, application.Tx) error) error {
	return fn(ctx, u.tx)
}

// fakeSealer — deterministik mührer.
type fakeSealer struct {
	valid bool
	err   error
}

const (
	fDigest = "8fc44e1a9ca3ce9159d59c5c41a6e4ca77ef58f15fa274905cce8e1c5242b0cf"
	fSHA    = "136a276561a8d257afa8edb57b3bb210e6b7e5c1a8a8e0a7c0bb9a6e1d0a1b2c"
	fSig    = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	fPub    = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

func (s fakeSealer) Seal(_ context.Context, content []byte) (digest, sha, sig, pub string, err error) {
	if s.err != nil {
		return "", "", "", "", s.err
	}
	if len(content) == 0 {
		return "", "", "", "", errors.New("boş içerik")
	}
	return fDigest, fSHA, fSig, fPub, nil
}

func (s fakeSealer) Verify(context.Context, string, string, string) (bool, error) {
	return s.valid, s.err
}

type clk struct{ t time.Time }

func (c clk) Now() time.Time { return c.t }

func itoa(n int) string {
	var b [12]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

func setup() (memUoW, *memRepo, *memEv) {
	r, ev := newRepo(), &memEv{}
	return memUoW{tx: memTx{r: r, ev: ev}}, r, ev
}

var eFixed = clk{t: time.Date(2026, 2, 1, 10, 0, 0, 0, time.UTC)}

func TestUploadEvidence_Flow(t *testing.T) {
	t.Parallel()
	uow, repo, ev := setup()
	uc := application.NewUploadEvidence(uow, eFixed)

	dto, err := uc.Execute(context.Background(), application.UploadInput{
		CaseID: "c1", UploadedBy: "u1", Filename: "rapor.pdf",
		ContentType: "application/pdf", Content: []byte("%PDF-1.4 içerik"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if dto.State != "uploaded" || dto.Size == 0 {
		t.Fatalf("dto: %+v", dto)
	}
	if len(ev.got) != 1 || ev.got[0].Type != "evidence.EvidenceUploaded" {
		t.Fatalf("olay: %+v", ev.got)
	}
	// zincir kaydı
	if chain := repo.custody[dto.ID]; len(chain) != 1 || chain[0].Action != domain.CustodyUploaded {
		t.Fatalf("zincir: %+v", chain)
	}
}

func TestUploadEvidence_RejectsEmptyAndBadType(t *testing.T) {
	t.Parallel()
	uow, _, _ := setup()
	uc := application.NewUploadEvidence(uow, eFixed)

	if _, err := uc.Execute(context.Background(), application.UploadInput{
		UploadedBy: "u1", Filename: "a.pdf", ContentType: "application/pdf", Content: nil,
	}); !errors.Is(err, domain.ErrEmptyFile) {
		t.Fatalf("boş: %v", err)
	}
	if _, err := uc.Execute(context.Background(), application.UploadInput{
		UploadedBy: "u1", Filename: "a.exe", ContentType: "application/x-msdownload", Content: []byte("x"),
	}); !errors.Is(err, domain.ErrUnsupportedType) {
		t.Fatalf("tür: %v", err)
	}
}

func TestSealEvidence_Flow(t *testing.T) {
	t.Parallel()
	uow, repo, ev := setup()
	upload := application.NewUploadEvidence(uow, eFixed)
	seal := application.NewSealEvidence(uow, fakeSealer{}, eFixed)

	up, _ := upload.Execute(context.Background(), application.UploadInput{
		CaseID: "c1", UploadedBy: "u1", Filename: "delil.pdf",
		ContentType: "application/pdf", Content: []byte("delil içeriği"),
	})
	ev.got = nil

	sealed, err := seal.Execute(context.Background(), application.SealInput{
		EvidenceID: up.ID, ActorID: "u1", Content: []byte("delil içeriği"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if sealed.State != "sealed" || sealed.Digest != fDigest {
		t.Fatalf("mühür: %+v", sealed)
	}
	if len(ev.got) != 1 || ev.got[0].Type != "evidence.EvidenceSealed" {
		t.Fatalf("olay: %+v", ev.got)
	}
	// zincirde sealed kaydı
	chain := repo.custody[up.ID]
	if len(chain) != 2 || chain[1].Action != domain.CustodySealed {
		t.Fatalf("zincir: %+v", chain)
	}
	// ikinci mühür reddedilir
	if _, err := seal.Execute(context.Background(), application.SealInput{EvidenceID: up.ID, ActorID: "u1", Content: []byte("x")}); !errors.Is(err, domain.ErrAlreadySealed) {
		t.Fatalf("çift mühür: %v", err)
	}
}

func TestSealEvidence_SealerErrorPropagates(t *testing.T) {
	t.Parallel()
	uow, _, _ := setup()
	upload := application.NewUploadEvidence(uow, eFixed)
	seal := application.NewSealEvidence(uow, fakeSealer{err: errors.New("binary yok")}, eFixed)

	up, _ := upload.Execute(context.Background(), application.UploadInput{
		CaseID: "c1", UploadedBy: "u1", Filename: "a.pdf", ContentType: "application/pdf", Content: []byte("x"),
	})
	if _, err := seal.Execute(context.Background(), application.SealInput{EvidenceID: up.ID, ActorID: "u1", Content: []byte("x")}); err == nil {
		t.Fatal("sealer hatası yukarı taşınmalı")
	}
}

func TestVerifyEvidence(t *testing.T) {
	t.Parallel()
	uow, _, _ := setup()
	upload := application.NewUploadEvidence(uow, eFixed)
	seal := application.NewSealEvidence(uow, fakeSealer{}, eFixed)

	up, _ := upload.Execute(context.Background(), application.UploadInput{
		CaseID: "c1", UploadedBy: "u1", Filename: "a.pdf", ContentType: "application/pdf", Content: []byte("x"),
	})
	// mühürsüz doğrulama hata
	verify := application.NewVerifyEvidence(uow, fakeSealer{valid: true}, eFixed)
	if _, err := verify.Execute(context.Background(), up.ID, "u1"); !errors.Is(err, domain.ErrNotSealed) {
		t.Fatalf("mühürsüz doğrulama: %v", err)
	}
	if _, err := seal.Execute(context.Background(), application.SealInput{EvidenceID: up.ID, ActorID: "u1", Content: []byte("x")}); err != nil {
		t.Fatal(err)
	}
	res, err := verify.Execute(context.Background(), up.ID, "u1")
	if err != nil {
		t.Fatal(err)
	}
	if !res.Valid || !res.ChainIntact {
		t.Fatalf("doğrulama: %+v", res)
	}

	// geçersiz imza
	badVerify := application.NewVerifyEvidence(uow, fakeSealer{valid: false}, eFixed)
	bad, err := badVerify.Execute(context.Background(), up.ID, "u1")
	if err != nil || bad.Valid {
		t.Fatalf("geçersiz imza: %v %+v", err, bad)
	}
}

func TestEvidenceContent_NotInEvents(t *testing.T) {
	t.Parallel()
	uow, _, ev := setup()
	upload := application.NewUploadEvidence(uow, eFixed)
	secret := "TCKN-12345678901-gizli"
	if _, err := upload.Execute(context.Background(), application.UploadInput{
		CaseID: "c1", UploadedBy: "u1", Filename: "x.txt", ContentType: "text/plain", Content: []byte(secret),
	}); err != nil {
		t.Fatal(err)
	}
	for _, e := range ev.got {
		for k, v := range e.Payload {
			if strings.Contains(v, "TCKN") || strings.Contains(v, "gizli") {
				t.Fatalf("olay PII içeriyor: %s=%s", k, v)
			}
		}
	}
}
