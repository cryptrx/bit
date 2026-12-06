package session_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/cryptrx/bit/internal/platform/session"
)

func TestSession_SetGetClear(t *testing.T) {
	t.Parallel()
	m := session.New("test-secret-32-bytes-minimum-xxxx", false)

	rec := httptest.NewRecorder()
	m.Set(rec, "user-42")
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("çerez sayısı: %d", len(cookies))
	}

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", http.NoBody)
	req.AddCookie(cookies[0])
	uid, ok := m.Get(req)
	if !ok || uid != "user-42" {
		t.Fatalf("get: ok=%v uid=%q", ok, uid)
	}

	rec2 := httptest.NewRecorder()
	m.Clear(rec2)
	if len(rec2.Result().Cookies()) != 1 {
		t.Fatal("clear çerez yazmalı")
	}
}

func TestSession_RejectsTamperedCookie(t *testing.T) {
	t.Parallel()
	m := session.New("test-secret-32-bytes-minimum-xxxx", false)

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", http.NoBody)
	req.AddCookie(&http.Cookie{ //nolint:gosec // test çerezi
		Name:  "bit_session",
		Value: "dXNlci00Mg.forged-signature",
	})
	if _, ok := m.Get(req); ok {
		t.Fatal("sahte imzalı çerez reddedilmeli")
	}
}

func TestSession_MissingCookie(t *testing.T) {
	t.Parallel()
	m := session.New("test-secret-32-bytes-minimum-xxxx", false)
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", http.NoBody)
	if _, ok := m.Get(req); ok {
		t.Fatal("çerez yoksa ok=false olmalı")
	}
}

func TestSession_WrongSecretRejects(t *testing.T) {
	t.Parallel()
	a := session.New("secret-a-32-bytes-minimum-xxxxxxxxx", false)
	b := session.New("secret-b-32-bytes-minimum-yyyyyyyyy", false)

	rec := httptest.NewRecorder()
	a.Set(rec, "u1")
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", http.NoBody)
	req.AddCookie(rec.Result().Cookies()[0])

	if _, ok := b.Get(req); ok {
		t.Fatal("farklı sırla imzalanmış çerez reddedilmeli")
	}
}
