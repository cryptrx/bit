package clientip_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/cryptrx/bit/internal/platform/clientip"
)

func run(t *testing.T, trusted []string, remote, xff string) string {
	t.Helper()
	var got string
	h := clientip.Middleware(trusted)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		got = r.RemoteAddr
	}))
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
	req.RemoteAddr = remote
	if xff != "" {
		req.Header.Set("X-Forwarded-For", xff)
	}
	h.ServeHTTP(httptest.NewRecorder(), req)
	return got
}

func TestNoTrustedProxyIgnoresXFF(t *testing.T) {
	t.Parallel()
	// güvenilir proxy yok → saldırgan XFF ile IP değiştiremez
	got := run(t, nil, "203.0.113.9:5555", "1.2.3.4")
	if got != "203.0.113.9:5555" {
		t.Fatalf("XFF'e güvenilmemeli: %q", got)
	}
}

func TestTrustedProxyResolvesClient(t *testing.T) {
	t.Parallel()
	got := run(t, []string{"10.0.0.0/8"}, "10.1.2.3:4444", "198.51.100.7, 10.1.2.3")
	if got != "198.51.100.7" {
		t.Fatalf("gerçek istemci: %q", got)
	}
}

func TestUntrustedRemoteIgnoresXFF(t *testing.T) {
	t.Parallel()
	got := run(t, []string{"10.0.0.0/8"}, "203.0.113.9:5555", "198.51.100.7")
	if got != "203.0.113.9:5555" {
		t.Fatalf("güvenilmez kaynaktan XFF yok sayılmalı: %q", got)
	}
}

func TestSpoofedLeftmostIgnored(t *testing.T) {
	t.Parallel()
	// saldırgan en sola sahte IP koyar; sağdaki gerçek istemci seçilmeli
	got := run(t, []string{"10.0.0.0/8"}, "10.1.2.3:4444", "1.1.1.1, 198.51.100.7, 10.1.2.3")
	if got != "198.51.100.7" {
		t.Fatalf("sahte en-sol IP atlanmalı: %q", got)
	}
}

func TestAllTrustedFallsBack(t *testing.T) {
	t.Parallel()
	got := run(t, []string{"10.0.0.0/8"}, "10.1.2.3:4444", "10.9.9.9")
	if got != "10.1.2.3:4444" {
		t.Fatalf("hepsi güvenilirse RemoteAddr korunmalı: %q", got)
	}
}
