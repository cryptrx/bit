// Package adapters — identity HTTP işleyicileri (chi).
// Kural: view ≤ 40 satır; iş kuralı domain/application'da.
package adapters

import (
	"errors"
	"net/http"
	"strconv"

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
	passwd   *application.ChangePassword
	profile  *application.ChangeDisplayName
	getprof  *application.GetProfile
	sessions *session.Manager
}

// NewHandler — bağımlılıkları enjekte eder.
func NewHandler(
	register *application.RegisterUser,
	auth *application.AuthenticateUser,
	passwd *application.ChangePassword,
	profile *application.ChangeDisplayName,
	getprof *application.GetProfile,
	sessions *session.Manager,
) *Handler {
	return &Handler{
		register: register, auth: auth, passwd: passwd,
		profile: profile, getprof: getprof, sessions: sessions,
	}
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

// Settings — GET /settings — profil ve tercihler sayfası.
func (h *Handler) Settings(w http.ResponseWriter, r *http.Request) {
	userID, _ := h.sessions.Get(r)
	if userID == "" {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	user, err := h.getprof.Execute(r.Context(), userID)
	if err != nil {
		http.Error(w, "profil okunamadı", http.StatusInternalServerError)
		return
	}
	h.render(w, r, views.SettingsPage(views.SettingsView{
		UserID: user.ID, Email: user.Email.String(), DisplayName: user.DisplayName, Active: user.IsActive,
	}))
}

// UpdateDisplayName — POST /settings/profile (HTMX, JSON).
func (h *Handler) UpdateDisplayName(w http.ResponseWriter, r *http.Request) {
	userID, _ := h.sessions.Get(r)
	if userID == "" {
		writeJSONErr(w, http.StatusUnauthorized, "oturum bulunamadı")
		return
	}
	if err := r.ParseForm(); err != nil {
		writeJSONErr(w, http.StatusBadRequest, "geçersiz form")
		return
	}
	if err := h.profile.Execute(r.Context(), application.ChangeDisplayNameInput{
		UserID:      userID,
		DisplayName: r.PostFormValue("display_name"),
	}); err != nil {
		writeJSONErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSONErr(w, http.StatusOK, `{"ok":true}`)
}

// ChangePassword — POST /settings/password (HTMX, JSON).
func (h *Handler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	userID, _ := h.sessions.Get(r)
	if userID == "" {
		writeJSONErr(w, http.StatusUnauthorized, "oturum bulunamadı")
		return
	}
	if err := r.ParseForm(); err != nil {
		writeJSONErr(w, http.StatusBadRequest, "geçersiz form")
		return
	}
	err := h.passwd.Execute(r.Context(), application.ChangePasswordInput{
		UserID:          userID,
		CurrentPassword: r.PostFormValue("current_password"),
		NewPassword:     r.PostFormValue("new_password"),
	})
	if err != nil {
		writeJSONErr(w, statusForIdentity(err), identityErrMsg(err))
		return
	}
	writeJSONErr(w, http.StatusOK, `{"ok":true}`)
}

// statusForIdentity — hataya HTTP durumu seçer.
func statusForIdentity(err error) int {
	switch {
	case errors.Is(err, domain.ErrInvalidCredentials):
		return http.StatusUnauthorized
	case errors.Is(err, domain.ErrWeakPassword),
		errors.Is(err, domain.ErrPasswordUnchanged):
		return http.StatusBadRequest
	default:
		return http.StatusBadRequest
	}
}

// identityErrMsg — hatayı Türkçe mesaja çevirir.
func identityErrMsg(err error) string {
	switch {
	case errors.Is(err, domain.ErrInvalidCredentials):
		return "Mevcut parola hatalı."
	case errors.Is(err, domain.ErrWeakPassword):
		return "Yeni parola en az 12 karakter olmalı ve yalnız rakam olamaz."
	case errors.Is(err, domain.ErrPasswordUnchanged):
		return "Yeni parola mevcut parolayla aynı olamaz."
	case errors.Is(err, domain.ErrInvalidDisplayName):
		return "Görünen ad boş olamaz ve 100 karakteri geçemez."
	default:
		return "İşlem başarısız, tekrar deneyin."
	}
}

// writeJSONErr — küçük JSON yardımcısı.
func writeJSONErr(w http.ResponseWriter, code int, body string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	if body == "" {
		body = `{"ok":false}`
	}
	if body[0] != '{' && body[0] != '"' {
		// ham mesaj → JSON kaçışlı sarmala
		body = `{"error":` + strconv.Quote(body) + `}`
	}
	_, _ = w.Write([]byte(body))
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
