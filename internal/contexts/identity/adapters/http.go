// Package adapters — identity HTTP işleyicileri (chi).
// Kural: view ≤ 40 satır; iş kuralı domain/application'da.
package adapters

import (
	"errors"
	"net/http"

	"github.com/a-h/templ"

	"github.com/cryptrx/bit/internal/contexts/identity/application"
	"github.com/cryptrx/bit/internal/contexts/identity/domain"
	"github.com/cryptrx/bit/internal/platform/session"
	"github.com/cryptrx/bit/web/views"
)

// Handler — identity HTTP katmanı.
type Handler struct {
	register *application.RegisterUser
	auth     *application.AuthenticateUser
	sessions *session.Manager
}

// NewHandler — bağımlılıkları enjekte eder.
func NewHandler(
	register *application.RegisterUser,
	auth *application.AuthenticateUser,
	sessions *session.Manager,
) *Handler {
	return &Handler{register: register, auth: auth, sessions: sessions}
}

// RegisterForm — GET /register.
func (h *Handler) RegisterForm(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, views.RegisterPage(""))
}

// Register — POST /register.
func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "geçersiz form", http.StatusBadRequest)
		return
	}
	out, err := h.register.Execute(r.Context(), application.RegisterInput{
		Email:       r.PostFormValue("email"),
		Password:    r.PostFormValue("password"),
		DisplayName: r.PostFormValue("display_name"),
	})
	if err != nil {
		h.render(w, r, views.RegisterPage(mapError(err)))
		return
	}
	h.sessions.Set(w, out.UserID)
	http.Redirect(w, r, "/dashboard", http.StatusSeeOther)
}

// LoginForm — GET /login.
func (h *Handler) LoginForm(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, views.LoginPage(""))
}

// Login — POST /login.
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "geçersiz form", http.StatusBadRequest)
		return
	}
	user, err := h.auth.Execute(r.Context(), application.AuthenticateInput{
		Email:    r.PostFormValue("email"),
		Password: r.PostFormValue("password"),
	})
	if err != nil {
		h.render(w, r, views.LoginPage("E-posta veya parola hatalı."))
		return
	}
	h.sessions.Set(w, user.ID)
	http.Redirect(w, r, "/dashboard", http.StatusSeeOther)
}

// Logout — POST /logout.
func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	h.sessions.Clear(w)
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

// render — templ bileşenini güvenli biçimde yazar (hata kontrolü).
func (h *Handler) render(w http.ResponseWriter, r *http.Request, c templ.Component) {
	if err := c.Render(r.Context(), w); err != nil {
		http.Error(w, "render", http.StatusInternalServerError)
	}
}

// mapError — domain hatasını kullanıcı mesajına çevirir.
func mapError(err error) string {
	switch {
	case errors.Is(err, domain.ErrInvalidEmail):
		return "Geçerli bir e-posta girin."
	case errors.Is(err, domain.ErrWeakPassword):
		return "Parola en az 12 karakter olmalı ve yalnız rakam olamaz."
	case errors.Is(err, domain.ErrEmailAlreadyExists):
		return "Bu e-posta zaten kayıtlı."
	default:
		return "Bir hata oluştu, tekrar deneyin."
	}
}
