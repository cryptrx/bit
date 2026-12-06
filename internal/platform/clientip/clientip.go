// Package clientip — güvenilir proxy'lerden gelen istemci IP'sini çözer.
//
// chi'nin deprecated RealIP middleware'i XFF'i koşulsuz okur ve IP sahteciliğine
// açıktır (GHSA-3fxj-6jh8-hvhx). Burada yalnızca GÜVENİLEN proxy CIDR'lerinden
// gelen isteklerde X-Forwarded-For'un en sağındaki güvenilmez adresi alırız.
package clientip

import (
	"net"
	"net/http"
	"strings"
)

// Middleware — trustedProxyCIDR boşsa hiçbir başlığa güvenmez (yalnız RemoteAddr).
func Middleware(trustedProxyCIDRs []string) func(http.Handler) http.Handler {
	nets := parseCIDRs(trustedProxyCIDRs)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if ip := resolve(r, nets); ip != "" {
				r.RemoteAddr = ip
			}
			next.ServeHTTP(w, r)
		})
	}
}

// resolve — güvenilir proxy zincirinde gerçek istemci IP'sini bulur.
func resolve(r *http.Request, trusted []*net.IPNet) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	// Doğrudan bağlantı güvenilir bir proxy'den gelmiyorsa başlıklara güvenme.
	if !isTrusted(net.ParseIP(host), trusted) {
		return ""
	}

	xff := r.Header.Get("X-Forwarded-For")
	if xff == "" {
		return ""
	}
	parts := strings.Split(xff, ",")
	// Sağdan sola: ilk güvenilmez adres gerçek istemcidir.
	for i := len(parts) - 1; i >= 0; i-- {
		candidate := strings.TrimSpace(parts[i])
		ip := net.ParseIP(candidate)
		if ip == nil {
			continue
		}
		if !isTrusted(ip, trusted) {
			return candidate
		}
	}
	return ""
}

func isTrusted(ip net.IP, trusted []*net.IPNet) bool {
	if ip == nil {
		return false
	}
	for _, n := range trusted {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

func parseCIDRs(cidrs []string) []*net.IPNet {
	out := make([]*net.IPNet, 0, len(cidrs))
	for _, c := range cidrs {
		_, n, err := net.ParseCIDR(strings.TrimSpace(c))
		if err == nil {
			out = append(out, n)
		}
	}
	return out
}
