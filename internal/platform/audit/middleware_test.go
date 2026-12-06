package audit

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/cryptrx/bit/internal/platform/session"
)

func TestParseEntity(t *testing.T) {
	t.Parallel()
	cases := []struct {
		path     string
		wantType string
		wantID   string
	}{
		{"/api/cases/cases/0ddb4f94-702f-4d80-80c4-a9b162acfdaf/assign", "cases/cases", "0ddb4f94-702f-4d80-80c4-a9b162acfdaf"},
		{"/api/funding/campaigns/afet/donations", "funding/campaigns", ""},
		{"/api/evidence", "evidence", ""},
		{"/register", "register", ""},
	}
	for _, tc := range cases {
		gotType, gotID := parseEntity(tc.path)
		if gotType != tc.wantType || gotID != tc.wantID {
			t.Fatalf("%s → (%q,%q), beklenen (%q,%q)", tc.path, gotType, gotID, tc.wantType, tc.wantID)
		}
	}
}

func TestLooksLikeID(t *testing.T) {
	t.Parallel()
	if !looksLikeID("0ddb4f94-702f-4d80-80c4-a9b162acfdaf") {
		t.Fatal("UUID tanınmalı")
	}
	if !looksLikeID("12345") {
		t.Fatal("sayı tanınmalı")
	}
	if looksLikeID("afet-fonu") || looksLikeID("") {
		t.Fatal("slug/içi boş ID sayılmamalı")
	}
}

func TestActionFor(t *testing.T) {
	t.Parallel()
	if actionFor(http.MethodPost) != "create" || actionFor(http.MethodDelete) != "delete" ||
		actionFor(http.MethodPatch) != "update" {
		t.Fatal("metod eşlemesi hatalı")
	}
}

func TestMiddleware_SkipsReadsAndInfra(t *testing.T) {
	t.Parallel()
	s := session.New("test-secret-32-bytes-minimum-xxxx", false)
	var called int
	// Writer nil: middleware yalnız goroutine içinde kullanır; GET'te hiç çağırmaz.
	mw := Middleware(nil, s)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called++
		w.WriteHeader(http.StatusOK)
	}))

	for _, method := range []string{http.MethodGet, http.MethodHead, http.MethodOptions} {
		mw.ServeHTTP(httptest.NewRecorder(),
			httptest.NewRequestWithContext(context.Background(), method, "/api/cases/cases", http.NoBody))
	}
	mw.ServeHTTP(httptest.NewRecorder(),
		httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/metrics", http.NoBody))

	if called != 4 {
		t.Fatalf("tüm istekler handler'a ulaşmalı: %d", called)
	}
}

func TestStatusRecorder(t *testing.T) {
	t.Parallel()
	rec := httptest.NewRecorder()
	sw := &statusRecorder{ResponseWriter: rec, status: 200}
	sw.WriteHeader(http.StatusCreated)
	if sw.status != http.StatusCreated {
		t.Fatalf("durum yakalanmalı: %d", sw.status)
	}
}

func TestCodeStr(t *testing.T) {
	t.Parallel()
	if codeStr(0) != "0" || codeStr(200) != "200" || codeStr(409) != "409" {
		t.Fatalf("kod: %s %s %s", codeStr(0), codeStr(200), codeStr(409))
	}
}
