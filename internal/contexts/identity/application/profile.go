package application

import (
	"context"
	"errors"
	"strings"

	"github.com/cryptrx/bit/internal/contexts/identity/domain"
)

// ---- Use case: ChangePassword ----

// ChangePasswordInput — parola değiştirme isteği.
type ChangePasswordInput struct {
	UserID          string
	CurrentPassword string
	NewPassword     string
}

// ChangePassword — parola değiştirme (mevcut parola doğrulanır).
type ChangePassword struct {
	repo   UserRepository
	hasher Hasher
}

// NewChangePassword — enjeksiyon.
func NewChangePassword(repo UserRepository, hasher Hasher) *ChangePassword {
	return &ChangePassword{repo: repo, hasher: hasher}
}

// Execute — parolayı değiştirir.
func (uc *ChangePassword) Execute(ctx context.Context, in ChangePasswordInput) error {
	if in.UserID == "" {
		return domain.ErrInvalidCredentials
	}
	user, err := uc.repo.FindByID(ctx, in.UserID)
	if err != nil {
		return domain.ErrInvalidCredentials
	}
	ok, err := uc.hasher.Verify(in.CurrentPassword, user.PasswordHash)
	if err != nil || !ok {
		return domain.ErrInvalidCredentials
	}
	if vErr := domain.ValidatePassword(in.NewPassword, user.Email); vErr != nil {
		return vErr
	}
	if in.NewPassword == in.CurrentPassword {
		return domain.ErrPasswordUnchanged
	}
	hash, err := uc.hasher.Hash(in.NewPassword)
	if err != nil {
		return err
	}
	return uc.repo.UpdatePassword(ctx, user.ID, hash)
}

// ---- Use case: ChangeDisplayName ----

// ChangeDisplayNameInput — görünen ad değiştirme isteği.
type ChangeDisplayNameInput struct {
	UserID      string
	DisplayName string
}

// ChangeDisplayName — profil adı değiştirme.
type ChangeDisplayName struct {
	repo UserRepository
}

// NewChangeDisplayName — enjeksiyon.
func NewChangeDisplayName(repo UserRepository) *ChangeDisplayName {
	return &ChangeDisplayName{repo: repo}
}

// Execute — görünen adı günceller.
func (uc *ChangeDisplayName) Execute(ctx context.Context, in ChangeDisplayNameInput) error {
	name := strings.TrimSpace(in.DisplayName)
	if name == "" || len([]rune(name)) > 100 {
		return domain.ErrInvalidDisplayName
	}
	if in.UserID == "" {
		return domain.ErrInvalidCredentials
	}
	return uc.repo.UpdateDisplayName(ctx, in.UserID, name)
}

// ---- Use case: GetProfile ----

// GetProfile — oturum kullanıcısının profilini döner.
type GetProfile struct {
	repo UserRepository
}

// NewGetProfile — enjeksiyon.
func NewGetProfile(repo UserRepository) *GetProfile {
	return &GetProfile{repo: repo}
}

// Execute — kullanıcıyı ID ile getirir.
func (uc *GetProfile) Execute(ctx context.Context, userID string) (domain.UserAccount, error) {
	if userID == "" {
		return domain.UserAccount{}, errors.New("kullanıcı kimliği boş")
	}
	return uc.repo.FindByID(ctx, userID)
}
