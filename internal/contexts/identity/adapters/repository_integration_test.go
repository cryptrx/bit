//go:build integration

package adapters_test

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/cryptrx/bit/internal/contexts/identity/adapters"
	"github.com/cryptrx/bit/internal/contexts/identity/domain"
	"github.com/cryptrx/bit/internal/platform/outbox"
)

// Entegrasyon testleri gerçek PostgreSQL ister.
// Çalıştır: BIT_TEST_DATABASE_URL=postgres://... go test -tags=integration ./...
func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("BIT_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("BIT_TEST_DATABASE_URL yok — entegrasyon testi atlandı")
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	t.Cleanup(pool.Close)
	// Tabloları temizle
	_, err = pool.Exec(context.Background(), `TRUNCATE users RESTART IDENTITY CASCADE`)
	if err != nil {
		t.Fatalf("truncate: %v", err)
	}
	if _, err := pool.Exec(context.Background(),
		`DELETE FROM platform_outbox WHERE event_type LIKE 'identity.%'`); err != nil {
		t.Fatalf("outbox temizleme: %v", err)
	}
	return pool
}

func TestPgUserRepository_CreateFindExists(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	repo := adapters.NewPgUserRepository(pool)

	email, _ := domain.ParseEmail("ali@example.com")

	if exists, err := repo.ExistsByEmail(ctx, email.String()); err != nil || exists {
		t.Fatalf("başlangıçta kullanıcı olmamalı: exists=%v err=%v", exists, err)
	}

	id, err := repo.Create(ctx, domain.NewUserAccount(email, "hash", "Ali"))
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if id == "" {
		t.Fatal("id boş")
	}

	exists, err := repo.ExistsByEmail(ctx, "ALI@example.com")
	if err != nil || !exists {
		t.Fatalf("büyük/küçük harf duyarsız kontrol: exists=%v err=%v", exists, err)
	}

	u, err := repo.FindByEmail(ctx, email.String())
	if err != nil {
		t.Fatalf("find: %v", err)
	}
	if u.ID != id || u.DisplayName != "Ali" {
		t.Fatalf("kullanıcı alanları: %+v", u)
	}
}

func TestPgUserRepository_FindMissing(t *testing.T) {
	pool := testPool(t)
	repo := adapters.NewPgUserRepository(pool)
	_, err := repo.FindByEmail(context.Background(), "yok@example.com")
	if err != domain.ErrInvalidCredentials {
		t.Fatalf("ErrInvalidCredentials bekleniyordu: %v", err)
	}
}

func TestOutboxPublisher_PersistsEvent(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	pub := outbox.New(pool)

	if err := pub.Publish(ctx, domain.UserRegistered("agg-1", "ali@example.com")); err != nil {
		t.Fatalf("publish: %v", err)
	}

	var count int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM platform_outbox
		 WHERE event_type = 'identity.UserRegistered' AND aggregate_id = $1`, "agg-1",
	).Scan(&count); err != nil {
		t.Fatalf("sorgu: %v", err)
	}
	if count != 1 {
		t.Fatalf("outbox kaydı: %d", count)
	}
}
