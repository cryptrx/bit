//go:build integration

package adapters_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	evadapters "github.com/cryptrx/bit/internal/contexts/evidence/adapters"
	evapp "github.com/cryptrx/bit/internal/contexts/evidence/application"
	evdom "github.com/cryptrx/bit/internal/contexts/evidence/domain"
)

func evPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("BIT_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("BIT_TEST_DATABASE_URL yok")
	}
	p, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	_, _ = p.Exec(context.Background(), `TRUNCATE custody_entries, evidence_items RESTART IDENTITY CASCADE`)
	_, _ = p.Exec(context.Background(), `DELETE FROM platform_outbox WHERE event_type LIKE 'evidence.%'`)
	return p
}

func TestEvidenceFlow_Integration(t *testing.T) {
	p := evPool(t)
	ctx := context.Background()
	uow := evadapters.NewEvidenceUoW(p)
	clock := evapp.NewClock()

	bin := anchorPath(t)
	secret := genKey(t, bin)
	sealer := evadapters.NewAnchorSealer(bin, secret)

	upload := evapp.NewUploadEvidence(uow, clock)
	seal := evapp.NewSealEvidence(uow, sealer, clock)
	verify := evapp.NewVerifyEvidence(uow, sealer, clock)

	content := []byte("delil içeriği: mobbing yazışması")
	up, err := upload.Execute(ctx, evapp.UploadInput{
		UploadedBy: "v1", Filename: "delil.txt", ContentType: "text/plain", Content: content,
	})
	if err != nil {
		t.Fatalf("yükleme: %v", err)
	}
	sealed, err := seal.Execute(ctx, evapp.SealInput{EvidenceID: up.ID, ActorID: "v1", Content: content})
	if err != nil {
		t.Fatalf("mühür: %v", err)
	}
	if sealed.State != "sealed" || len(sealed.Digest) != 64 {
		t.Fatalf("mühür: %+v", sealed)
	}
	res, err := verify.Execute(ctx, up.ID, "v1")
	if err != nil || !res.Valid || !res.ChainIntact {
		t.Fatalf("doğrulama: %v %+v", err, res)
	}

	repo := evadapters.NewPgEvidenceRepo(p)
	chain, err := repo.ListCustody(ctx, up.ID)
	if err != nil || len(chain) != 3 {
		t.Fatalf("zincir: %v len=%d", err, len(chain))
	}
	if chain[0].Action != evdom.CustodyUploaded || chain[1].Action != evdom.CustodySealed || chain[2].Action != evdom.CustodyVerified {
		t.Fatalf("zincir sırası: %+v", chain)
	}
	_, _ = p.Exec(ctx, `UPDATE custody_entries SET note='SAHTE'`)
	var tampered int
	_ = p.QueryRow(ctx, `SELECT count(*) FROM custody_entries WHERE note='SAHTE'`).Scan(&tampered)
	if tampered != 0 {
		t.Fatal("zincir güncellenebilir olmamalı")
	}
	_, _ = p.Exec(ctx, `DELETE FROM custody_entries`)
	var remaining int
	_ = p.QueryRow(ctx, `SELECT count(*) FROM custody_entries`).Scan(&remaining)
	if remaining != 3 {
		t.Fatalf("zincir silinebilir olmamalı: %d", remaining)
	}
}

func anchorPath(t *testing.T) string {
	t.Helper()
	for _, c := range []string{
		"../../../../tools/bit-anchor/target/release/bit-anchor",
		"../../../../tools/bit-anchor/target/debug/bit-anchor",
	} {
		if abs, err := filepath.Abs(c); err == nil {
			if _, statErr := os.Stat(abs); statErr == nil {
				return abs
			}
		}
	}
	t.Skip("bit-anchor binary yok")
	return ""
}

func genKey(t *testing.T, bin string) string {
	t.Helper()
	out, err := execCommand(bin, "keygen")
	if err != nil {
		t.Fatalf("keygen: %v", err)
	}
	var parsed struct {
		SecretKey string `json:"secret_key"`
	}
	if jsonErr := unmarshalJSON(out, &parsed); jsonErr != nil {
		t.Fatal(jsonErr)
	}
	return parsed.SecretKey
}

var _ = time.Now
