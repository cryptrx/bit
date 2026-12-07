// Package adapters — identity bağlamının dış dünya uygulamaları.
// PostgreSQL (repo) + argon2 (hasher) + outbox (events).
package adapters

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/argon2"

	"github.com/cryptrx/bit/internal/contexts/identity/application"
	"github.com/cryptrx/bit/internal/contexts/identity/domain"
)

// ---- UserRepository (Postgres) ----

// PgUserRepository — UserRepository portunun PostgreSQL uygulaması.
type PgUserRepository struct {
	pool *pgxpool.Pool
}

// NewPgUserRepository — repo üretir.
func NewPgUserRepository(pool *pgxpool.Pool) *PgUserRepository {
	return &PgUserRepository{pool: pool}
}

var _ application.UserRepository = (*PgUserRepository)(nil)

// ExistsByEmail — e-posta kayıtlı mı?
func (r *PgUserRepository) ExistsByEmail(ctx context.Context, email string) (bool, error) {
	var exists bool
	err := r.pool.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM users WHERE lower(email) = lower($1))`, email,
	).Scan(&exists)
	return exists, err
}

// Create — yeni kullanıcı ekler, id döner.
func (r *PgUserRepository) Create(ctx context.Context, u domain.UserAccount) (string, error) {
	var id string
	err := r.pool.QueryRow(ctx,
		`INSERT INTO users (email, password_hash, display_name, is_active)
		 VALUES ($1, $2, $3, $4) RETURNING id::text`,
		u.Email.String(), u.PasswordHash, u.DisplayName, u.IsActive,
	).Scan(&id)
	return id, err
}

// FindByEmail — e-postayla kullanıcı bulur.
func (r *PgUserRepository) FindByEmail(ctx context.Context, email string) (domain.UserAccount, error) {
	var (
		id, hash, display string
		active            bool
		emailVal          string
	)
	err := r.pool.QueryRow(ctx,
		`SELECT id::text, email, password_hash, display_name, is_active
		 FROM users WHERE lower(email) = lower($1)`, email,
	).Scan(&id, &emailVal, &hash, &display, &active)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.UserAccount{}, domain.ErrInvalidCredentials
	}
	if err != nil {
		return domain.UserAccount{}, err
	}
	parsed, parseErr := domain.ParseEmail(emailVal)
	if parseErr != nil {
		return domain.UserAccount{}, fmt.Errorf("saklı e-posta geçersiz: %w", parseErr)
	}
	return domain.UserAccount{
		ID: id, Email: parsed, PasswordHash: hash, DisplayName: display, IsActive: active,
	}, nil
}

// FindByID — kimlikle kullanıcı bulur.
func (r *PgUserRepository) FindByID(ctx context.Context, id string) (domain.UserAccount, error) {
	var (
		uid, hash, display string
		active             bool
		emailVal           string
	)
	err := r.pool.QueryRow(ctx,
		`SELECT id::text, email, password_hash, display_name, is_active
		 FROM users WHERE id = $1`, id,
	).Scan(&uid, &emailVal, &hash, &display, &active)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.UserAccount{}, domain.ErrInvalidCredentials
	}
	if err != nil {
		return domain.UserAccount{}, err
	}
	parsed, parseErr := domain.ParseEmail(emailVal)
	if parseErr != nil {
		return domain.UserAccount{}, fmt.Errorf("saklı e-posta geçersiz: %w", parseErr)
	}
	return domain.UserAccount{
		ID: uid, Email: parsed, PasswordHash: hash, DisplayName: display, IsActive: active,
	}, nil
}

// UpdatePassword — parola karmasını günceller.
func (r *PgUserRepository) UpdatePassword(ctx context.Context, id, passwordHash string) error {
	_, err := r.pool.Exec(ctx,
		`UPDATE users SET password_hash = $2, updated_at = now() WHERE id = $1`, id, passwordHash)
	return err
}

// UpdateDisplayName — görünen adı günceller.
func (r *PgUserRepository) UpdateDisplayName(ctx context.Context, id, displayName string) error {
	_, err := r.pool.Exec(ctx,
		`UPDATE users SET display_name = $2, updated_at = now() WHERE id = $1`, id, displayName)
	return err
}

// ---- Hasher (argon2id) ----

// Argon2Hasher — Hasher portunun argon2id uygulaması.
type Argon2Hasher struct{}

// NewArgon2Hasher — hasher üretir.
func NewArgon2Hasher() *Argon2Hasher { return &Argon2Hasher{} }

var _ application.Hasher = (*Argon2Hasher)(nil)

// Hash — argon2id ile hash üretir (salted, encoded string).
func (h *Argon2Hasher) Hash(password string) (string, error) {
	salt := randomSalt()
	key := argon2.IDKey([]byte(password), salt, 1, 64*1024, 4, 32)
	return encodeHash(salt, key), nil
}

// Verify — hash'i doğrular.
func (h *Argon2Hasher) Verify(password, encoded string) (bool, error) {
	salt, expected, err := decodeHash(encoded)
	if err != nil {
		return false, err
	}
	computed := argon2.IDKey([]byte(password), salt, 1, 64*1024, 4, 32)
	return constantTimeEqual(computed, expected), nil
}
