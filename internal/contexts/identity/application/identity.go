// Package application — identity use case'leri ve portları.
// Bağımlılık: yalnız domain + stdlib. Adapter importu YASAK.
package application

import (
	"context"
	"errors"

	"github.com/cryptrx/bit/internal/contexts/identity/domain"
	"github.com/cryptrx/bit/internal/platform/events"
)

// Portlar — dış dünyadan beklenen sözleşmeler (Dependency Inversion).

// UserRepository — kullanıcı saklama portu.
type UserRepository interface {
	ExistsByEmail(ctx context.Context, email string) (bool, error)
	Create(ctx context.Context, u domain.UserAccount) (string, error)
	FindByEmail(ctx context.Context, email string) (domain.UserAccount, error)
	FindByID(ctx context.Context, id string) (domain.UserAccount, error)
	UpdatePassword(ctx context.Context, id, passwordHash string) error
	UpdateDisplayName(ctx context.Context, id, displayName string) error
}

// Hasher — parola hash'leme portu.
type Hasher interface {
	Hash(password string) (string, error)
	Verify(password, hash string) (bool, error)
}

// EventPublisher — outbox'a olay yazma portu (paylaşılan çekirdek).
type EventPublisher = events.Publisher

// ---- Use case: RegisterUser ----

// RegisterInput — kayıt isteği.
type RegisterInput struct {
	Email       string
	Password    string
	DisplayName string
}

// RegisterOutput — kayıt sonucu.
type RegisterOutput struct {
	UserID string
}

// RegisterUser — yeni kullanıcı kaydı (tek uygulama işlemi).
type RegisterUser struct {
	repo   UserRepository
	hasher Hasher
	events EventPublisher
}

// NewRegisterUser — bağımlılıkları enjekte eder.
func NewRegisterUser(repo UserRepository, hasher Hasher, publisher EventPublisher) *RegisterUser {
	return &RegisterUser{repo: repo, hasher: hasher, events: publisher}
}

// Execute — iş kurallarını çalıştırır.
func (uc *RegisterUser) Execute(ctx context.Context, in RegisterInput) (RegisterOutput, error) {
	email, err := domain.ParseEmail(in.Email)
	if err != nil {
		return RegisterOutput{}, err
	}
	vErr := domain.ValidatePassword(in.Password, email)
	if vErr != nil {
		return RegisterOutput{}, vErr
	}

	exists, err := uc.repo.ExistsByEmail(ctx, email.String())
	if err != nil {
		return RegisterOutput{}, err
	}
	if exists {
		return RegisterOutput{}, domain.ErrEmailAlreadyExists
	}

	hash, err := uc.hasher.Hash(in.Password)
	if err != nil {
		return RegisterOutput{}, err
	}

	account := domain.NewUserAccount(email, hash, in.DisplayName)
	id, err := uc.repo.Create(ctx, account)
	if err != nil {
		return RegisterOutput{}, err
	}

	if err := uc.events.Publish(ctx, domain.UserRegistered(id, email.String())); err != nil {
		return RegisterOutput{}, err
	}
	return RegisterOutput{UserID: id}, nil
}

// ---- Use case: AuthenticateUser ----

// AuthenticateInput — giriş isteği.
type AuthenticateInput struct {
	Email    string
	Password string
}

// AuthenticateUser — kimlik doğrulama.
type AuthenticateUser struct {
	repo   UserRepository
	hasher Hasher
}

// NewAuthenticateUser — bağımlılıkları enjekte eder.
func NewAuthenticateUser(repo UserRepository, hasher Hasher) *AuthenticateUser {
	return &AuthenticateUser{repo: repo, hasher: hasher}
}

// Execute — parola doğrular ve kullanıcıyı döner.
func (uc *AuthenticateUser) Execute(ctx context.Context, in AuthenticateInput) (domain.UserAccount, error) {
	email, err := domain.ParseEmail(in.Email)
	if err != nil {
		return domain.UserAccount{}, domain.ErrInvalidCredentials
	}
	user, err := uc.repo.FindByEmail(ctx, email.String())
	if err != nil {
		if errors.Is(err, domain.ErrInvalidCredentials) {
			return domain.UserAccount{}, domain.ErrInvalidCredentials
		}
		return domain.UserAccount{}, err
	}
	ok, err := uc.hasher.Verify(in.Password, user.PasswordHash)
	if err != nil || !ok {
		return domain.UserAccount{}, domain.ErrInvalidCredentials
	}
	if !user.IsActive {
		return domain.UserAccount{}, domain.ErrInvalidCredentials
	}
	return user, nil
}
