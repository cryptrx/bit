//go:build integration

package audit_test

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/cryptrx/bit/internal/platform/audit"
)

func pool(t *testing.T) *pgxpool.Pool {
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

	// Önceki test koşusundan kalmış olabilecek RULE durumunu sıfırla.
	_, _ = p.Exec(context.Background(), `ALTER TABLE audit_log ENABLE RULE audit_no_update`)
	_, _ = p.Exec(context.Background(), `ALTER TABLE audit_log ENABLE RULE audit_no_delete`)
	_, _ = p.Exec(context.Background(), `TRUNCATE audit_log RESTART IDENTITY`)
	return p
}

func TestAudit_ChainIntegrity(t *testing.T) {
	p := pool(t)
	ctx := context.Background()
	w := audit.New(p)

	for i := 0; i < 3; i++ {
		if _, err := w.Record(ctx, audit.RecordInput{
			ActorID: "user-1", Action: "create", EntityType: "case", EntityID: "c1",
			Metadata: map[string]string{"i": "test"},
		}); err != nil {
			t.Fatalf("record %d: %v", i, err)
		}
	}

	res, err := w.Verify(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if res.Total != 3 || !res.Valid {
		t.Fatalf("doğrulama: %+v", res)
	}
}

func TestAudit_AppendOnlyByDefault(t *testing.T) {
	p := pool(t)
	ctx := context.Background()
	w := audit.New(p)

	for i := 0; i < 3; i++ {
		_, _ = w.Record(ctx, audit.RecordInput{ActorID: "u", Action: "x", EntityType: "t", EntityID: "e"})
	}

	// RULE etkin → UPDATE/DELETE etkisiz
	tag, err := p.Exec(ctx, `UPDATE audit_log SET actor_id='HACKER'`)
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if tag.RowsAffected() != 0 {
		t.Fatalf("RULE etkin olmalı, etkilenen: %d", tag.RowsAffected())
	}
	tag, err = p.Exec(ctx, `DELETE FROM audit_log`)
	if err != nil {
		t.Fatalf("delete: %v", err)
	}
	if tag.RowsAffected() != 0 {
		t.Fatalf("DELETE etkisiz olmalı, etkilenen: %d", tag.RowsAffected())
	}

	var n int
	_ = p.QueryRow(ctx, `SELECT count(*) FROM audit_log`).Scan(&n)
	if n != 3 {
		t.Fatalf("kayıt sayısı korunmalı: %d", n)
	}

	// Zincir hâlâ sağlam
	res, _ := w.Verify(ctx)
	if !res.Valid || res.Total != 3 {
		t.Fatalf("doğrulama: %+v", res)
	}
}

func TestAudit_DetectsTampering(t *testing.T) {
	p := pool(t)
	ctx := context.Background()
	w := audit.New(p)

	for i := 0; i < 3; i++ {
		_, _ = w.Record(ctx, audit.RecordInput{ActorID: "u", Action: "x", EntityType: "t", EntityID: "e"})
	}

	// Bozulmayı simüle et: RULE'u geçici kaldır, satırı değiştir.
	if _, err := p.Exec(ctx, `ALTER TABLE audit_log DISABLE RULE audit_no_update`); err != nil {
		t.Fatalf("disable rule: %v", err)
	}
	defer func() {
		_, _ = p.Exec(context.Background(), `ALTER TABLE audit_log ENABLE RULE audit_no_update`)
	}()

	tag, err := p.Exec(ctx, `UPDATE audit_log SET actor_id='HACKER' WHERE id=2`)
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if tag.RowsAffected() != 1 {
		t.Fatalf("bozulma uygulanmalı, etkilenen: %d", tag.RowsAffected())
	}

	res, verifyErr := w.Verify(ctx)
	if verifyErr != nil {
		t.Fatal(verifyErr)
	}
	if res.Valid {
		t.Fatalf("bozulmuş zincir geçerli görünmemeli: %+v", res)
	}
	if res.BrokenAtID != 2 {
		t.Fatalf("bozulma id: %d (2 bekleniyor)", res.BrokenAtID)
	}
}
