package adapters_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/cryptrx/bit/internal/contexts/identity/adapters"
	"github.com/cryptrx/bit/internal/contexts/identity/application"
	"github.com/cryptrx/bit/internal/contexts/identity/domain"
	"github.com/cryptrx/bit/internal/platform/events"
	"github.com/cryptrx/bit/internal/platform/session"
)

// --- fake'ler ---

type memRepo struct {
	users  map[string]domain.UserAccount
	nextID int
}

func newMemRepo() *memRepo { return &memRepo{users: map[string]domain.UserAccount{}, nextID: 1} }

func (r *memRepo) ExistsByEmail(_ context.Context, e string) (bool, error) {
	_, ok := r.users[e]
	return ok, nil
}

func (r *memRepo) Create(_ context.Context, u domain.UserAccount) (string, error) {
	id := "u" + strconv.Itoa(r.nextID)
	r.nextID++
	u.ID = id
	r.users[u.Email.String()] = u
	return id, nil
}

func (r *memRepo) FindByEmail(_ context.Context, e string) (domain.UserAccount, error) {
	u, ok := r.users[e]
	if !ok {
		return domain.UserAccount{}, domain.ErrInvalidCredentials
	}
	return u, nil
}

func (r *memRepo) FindByID(_ context.Context, _ string) (domain.UserAccount, error) {
	return domain.UserAccount{}, domain.ErrInvalidCredentials
}

func (r *memRepo) UpdatePassword(_ context.Context, _, _ string) error { return nil }

func (r *memRepo) UpdateDisplayName(_ context.Context, _, _ string) error { return nil }

type passHasher struct{}

func (passHasher) Hash(p string) (string, error)    { return "h:" + p, nil }
func (passHasher) Verify(p, h string) (bool, error) { return h == "h:"+p, nil }

type nopEvents struct{}

func (nopEvents) Publish(context.Context, ...events.Event) error { return nil }

func newHandler() (*adapters.Handler, *session.Manager) {
	repo := newMemRepo()
	s := session.New("test-secret-32-bytes-minimum-xxxxxxxx", false)
	h := adapters.NewHandler(
		application.NewRegisterUser(repo, passHasher{}, nopEvents{}),
		application.NewAuthenticateUser(repo, passHasher{}),
		application.NewChangePassword(repo, passHasher{}),
		application.NewChangeDisplayName(repo),
		application.NewGetProfile(repo),
		s,
	)
	return h, s
}

func form(values map[string]string) *http.Request {
	v := url.Values{}
	for k, val := range values {
		v.Set(k, val)
	}
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/", strings.NewReader(v.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return req
}

func TestHandler_RegisterAndLogin(t *testing.T) {
	t.Parallel()
	h, s := newHandler()

	// Kayıt
	rec := httptest.NewRecorder()
	h.Register(rec, form(map[string]string{
		"email": "ali@example.com", "password": "CorrectHorseBattery", "display_name": "Ali",
	}))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("kayıt sonrası yönlendirme beklenir, kod=%d", rec.Code)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("kayıt sonrası oturum çerezi yok")
	}

	// Dashboard erişimi (çerezli)
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/dashboard", http.NoBody)
	req.AddCookie(cookies[0])
	uid, ok := s.Get(req)
	if !ok || uid == "" {
		t.Fatal("oturum geçerli olmalı")
	}

	// Giriş
	rec2 := httptest.NewRecorder()
	h.Login(rec2, form(map[string]string{
		"email": "ali@example.com", "password": "CorrectHorseBattery",
	}))
	if rec2.Code != http.StatusSeeOther {
		t.Fatalf("giriş sonrası yönlendirme beklenir, kod=%d", rec2.Code)
	}
}

func TestHandler_RegisterInvalidEmailRendersError(t *testing.T) {
	t.Parallel()
	h, _ := newHandler()
	rec := httptest.NewRecorder()
	h.Register(rec, form(map[string]string{"email": "bad", "password": "CorrectHorseBattery"}))
	if rec.Code != http.StatusOK {
		t.Fatalf("hata durumunda form yeniden basılmalı, kod=%d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Geçerli bir e-posta") {
		t.Fatalf("hata mesajı gövdede yok: %s", rec.Body.String()[:200])
	}
}

func TestHandler_LoginWrongPassword(t *testing.T) {
	t.Parallel()
	h, _ := newHandler()
	// kullanıcıyı oluştur
	rec := httptest.NewRecorder()
	h.Register(rec, form(map[string]string{"email": "ali@example.com", "password": "CorrectHorseBattery"}))

	rec2 := httptest.NewRecorder()
	h.Login(rec2, form(map[string]string{"email": "ali@example.com", "password": "WrongPassword123"}))
	if rec2.Code != http.StatusOK {
		t.Fatalf("hatalı giriş form dönmeli, kod=%d", rec2.Code)
	}
	if !strings.Contains(rec2.Body.String(), "hatalı") {
		t.Fatal("hata mesajı yok")
	}
}

func TestHandler_FormPagesRender(t *testing.T) {
	t.Parallel()
	h, _ := newHandler()
	for name, fn := range map[string]http.HandlerFunc{
		"register": func(w http.ResponseWriter, r *http.Request) { h.RegisterForm(w, r) },
		"login":    func(w http.ResponseWriter, r *http.Request) { h.LoginForm(w, r) },
	} {
		rec := httptest.NewRecorder()
		fn(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", http.NoBody))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: kod=%d", name, rec.Code)
		}
		if !strings.Contains(rec.Body.String(), "<form") {
			t.Fatalf("%s: form yok", name)
		}
	}
}

func TestHandler_Logout(t *testing.T) {
	t.Parallel()
	h, _ := newHandler()
	rec := httptest.NewRecorder()
	h.Logout(rec, httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/logout", http.NoBody))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("çıkış yönlendirmeli, kod=%d", rec.Code)
	}
}
