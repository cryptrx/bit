package application_test

import (
	"context"
	"errors"
	"strconv"
	"testing"

	"github.com/cryptrx/bit/internal/contexts/identity/application"
	"github.com/cryptrx/bit/internal/contexts/identity/domain"
	"github.com/cryptrx/bit/internal/platform/events"
)

// ---- Fake'ler (port implementasyonları) ----

type fakeRepo struct {
	byEmail map[string]domain.UserAccount
	nextID  int
	failOn  string // "exists" | "create" | "find"
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{byEmail: map[string]domain.UserAccount{}, nextID: 1}
}

func (r *fakeRepo) ExistsByEmail(_ context.Context, email string) (bool, error) {
	if r.failOn == "exists" {
		return false, errors.New("db down")
	}
	_, ok := r.byEmail[email]
	return ok, nil
}

func (r *fakeRepo) Create(_ context.Context, u domain.UserAccount) (string, error) {
	if r.failOn == "create" {
		return "", errors.New("insert failed")
	}
	id := "user-" + strconv.Itoa(r.nextID)
	r.nextID++
	u.ID = id
	r.byEmail[u.Email.String()] = u
	return id, nil
}

func (r *fakeRepo) FindByEmail(_ context.Context, email string) (domain.UserAccount, error) {
	if r.failOn == "find" {
		return domain.UserAccount{}, errors.New("db down")
	}
	u, ok := r.byEmail[email]
	if !ok {
		return domain.UserAccount{}, domain.ErrInvalidCredentials
	}
	return u, nil
}

func (r *fakeRepo) FindByID(_ context.Context, _ string) (domain.UserAccount, error) {
	return domain.UserAccount{}, domain.ErrInvalidCredentials
}

func (r *fakeRepo) UpdatePassword(_ context.Context, _, _ string) error { return nil }

func (r *fakeRepo) UpdateDisplayName(_ context.Context, _, _ string) error { return nil }

type fakeHasher struct{}

func (fakeHasher) Hash(p string) (string, error) { return "hashed:" + p, nil }
func (fakeHasher) Verify(p, h string) (bool, error) {
	return h == "hashed:"+p, nil
}

type fakeEvents struct {
	published []events.Event
	fail      bool
}

func (e *fakeEvents) Publish(_ context.Context, evs ...events.Event) error {
	if e.fail {
		return errors.New("outbox down")
	}
	e.published = append(e.published, evs...)
	return nil
}

// ---- RegisterUser ----

func TestRegisterUser_HappyPath(t *testing.T) {
	t.Parallel()
	repo, ev := newFakeRepo(), &fakeEvents{}
	uc := application.NewRegisterUser(repo, fakeHasher{}, ev)

	out, err := uc.Execute(context.Background(), application.RegisterInput{
		Email: "Ali@Example.com", Password: "CorrectHorseBattery", DisplayName: "Ali",
	})
	if err != nil {
		t.Fatalf("beklenmeyen hata: %v", err)
	}
	if out.UserID == "" {
		t.Fatal("kullanıcı id boş")
	}
	if len(ev.published) != 1 || ev.published[0].Type != "identity.UserRegistered" {
		t.Fatalf("olay yayınlanmadı: %+v", ev.published)
	}
	if _, ok := repo.byEmail["ali@example.com"]; !ok {
		t.Fatal("kullanıcı normalize e-postayla saklanmalı")
	}
}

func TestRegisterUser_InvalidEmail(t *testing.T) {
	t.Parallel()
	uc := application.NewRegisterUser(newFakeRepo(), fakeHasher{}, &fakeEvents{})
	_, err := uc.Execute(context.Background(), application.RegisterInput{
		Email: "bad", Password: "CorrectHorseBattery",
	})
	if !errors.Is(err, domain.ErrInvalidEmail) {
		t.Fatalf("ErrInvalidEmail bekleniyordu: %v", err)
	}
}

func TestRegisterUser_WeakPassword(t *testing.T) {
	t.Parallel()
	uc := application.NewRegisterUser(newFakeRepo(), fakeHasher{}, &fakeEvents{})
	_, err := uc.Execute(context.Background(), application.RegisterInput{
		Email: "ali@example.com", Password: "short",
	})
	if !errors.Is(err, domain.ErrWeakPassword) {
		t.Fatalf("ErrWeakPassword bekleniyordu: %v", err)
	}
}

func TestRegisterUser_DuplicateEmail(t *testing.T) {
	t.Parallel()
	repo := newFakeRepo()
	uc := application.NewRegisterUser(repo, fakeHasher{}, &fakeEvents{})
	in := application.RegisterInput{Email: "ali@example.com", Password: "CorrectHorseBattery"}
	if _, err := uc.Execute(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	_, err := uc.Execute(context.Background(), in)
	if !errors.Is(err, domain.ErrEmailAlreadyExists) {
		t.Fatalf("ErrEmailAlreadyExists bekleniyordu: %v", err)
	}
}

func TestRegisterUser_RepoError(t *testing.T) {
	t.Parallel()
	repo := newFakeRepo()
	repo.failOn = "exists"
	uc := application.NewRegisterUser(repo, fakeHasher{}, &fakeEvents{})
	_, err := uc.Execute(context.Background(), application.RegisterInput{
		Email: "ali@example.com", Password: "CorrectHorseBattery",
	})
	if err == nil {
		t.Fatal("repo hatası yukarı taşınmalı")
	}
}

// ---- AuthenticateUser ----

func TestAuthenticate_HappyPath(t *testing.T) {
	t.Parallel()
	repo, ev := newFakeRepo(), &fakeEvents{}
	reg := application.NewRegisterUser(repo, fakeHasher{}, ev)
	if _, err := reg.Execute(context.Background(), application.RegisterInput{
		Email: "ali@example.com", Password: "CorrectHorseBattery",
	}); err != nil {
		t.Fatal(err)
	}

	auth := application.NewAuthenticateUser(repo, fakeHasher{})
	user, err := auth.Execute(context.Background(), application.AuthenticateInput{
		Email: "ALI@example.com", Password: "CorrectHorseBattery",
	})
	if err != nil {
		t.Fatalf("giriş başarısız: %v", err)
	}
	if !user.IsActive {
		t.Fatal("kullanıcı aktif olmalı")
	}
}

func TestAuthenticate_WrongPassword(t *testing.T) {
	t.Parallel()
	repo := newFakeRepo()
	reg := application.NewRegisterUser(repo, fakeHasher{}, &fakeEvents{})
	if _, err := reg.Execute(context.Background(), application.RegisterInput{
		Email: "ali@example.com", Password: "CorrectHorseBattery",
	}); err != nil {
		t.Fatal(err)
	}
	auth := application.NewAuthenticateUser(repo, fakeHasher{})
	_, err := auth.Execute(context.Background(), application.AuthenticateInput{
		Email: "ali@example.com", Password: "WrongPassword123",
	})
	if !errors.Is(err, domain.ErrInvalidCredentials) {
		t.Fatalf("ErrInvalidCredentials bekleniyordu: %v", err)
	}
}

func TestAuthenticate_UnknownUser(t *testing.T) {
	t.Parallel()
	auth := application.NewAuthenticateUser(newFakeRepo(), fakeHasher{})
	_, err := auth.Execute(context.Background(), application.AuthenticateInput{
		Email: "yok@example.com", Password: "CorrectHorseBattery",
	})
	if !errors.Is(err, domain.ErrInvalidCredentials) {
		t.Fatalf("ErrInvalidCredentials bekleniyordu: %v", err)
	}
}
