package adapters_test

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/cryptrx/bit/internal/contexts/evidence/adapters"
)

// anchorBin — test için bit-anchor binary yolunu bulur.
func anchorBin(t *testing.T) string {
	t.Helper()
	candidates := []string{
		"../../../../tools/bit-anchor/target/release/bit-anchor",
		"../../../../tools/bit-anchor/target/debug/bit-anchor",
	}
	for _, c := range candidates {
		if abs, err := filepath.Abs(c); err == nil {
			if _, statErr := os.Stat(abs); statErr == nil {
				return abs
			}
		}
	}
	t.Skip("bit-anchor binary bulunamadı (cargo build --release gerekli)")
	return ""
}

// testKey — keygen çıktısından gizli anahtar üretir.
func testKey(t *testing.T, bin string) string {
	t.Helper()
	out, err := exec.Command(bin, "keygen").Output()
	if err != nil {
		t.Fatalf("keygen: %v", err)
	}
	var parsed struct {
		SecretKey string `json:"secret_key"`
	}
	if unmarshalErr := jsonUnmarshal(out, &parsed); unmarshalErr != nil {
		t.Fatal(unmarshalErr)
	}
	return parsed.SecretKey
}

func TestAnchorSealer_SealAndVerify(t *testing.T) {
	t.Parallel()
	bin := anchorBin(t)
	secret := testKey(t, bin)
	s := adapters.NewAnchorSealer(bin, secret)

	content := []byte("mobbing delil içeriği — 2026")
	digest, sha, sig, pub, err := s.Seal(context.Background(), content)
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	if len(digest) != 64 || len(sha) != 64 || len(sig) != 128 || len(pub) != 64 {
		t.Fatalf("uzunluklar: d=%d s=%d sig=%d pub=%d", len(digest), len(sha), len(sig), len(pub))
	}

	valid, err := s.Verify(context.Background(), digest, sig, pub)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if !valid {
		t.Fatal("geçerli imza doğrulanmalı")
	}

	// İmzayı boz → geçersiz
	badSig := "00" + sig[2:]
	if valid, _ := s.Verify(context.Background(), digest, badSig, pub); valid {
		t.Fatal("bozuk imza geçersiz olmalı")
	}
}

func TestAnchorSealer_SameContentSameDigest(t *testing.T) {
	t.Parallel()
	bin := anchorBin(t)
	secret := testKey(t, bin)
	s := adapters.NewAnchorSealer(bin, secret)

	content := []byte("aynı içerik")
	d1, _, _, _, err1 := s.Seal(context.Background(), content)
	d2, _, _, _, err2 := s.Seal(context.Background(), content)
	if err1 != nil || err2 != nil {
		t.Fatalf("seal: %v %v", err1, err2)
	}
	if d1 != d2 {
		t.Fatalf("aynı içerik aynı digest: %s != %s", d1, d2)
	}
}

func TestAnchorSealer_EmptyContentRejected(t *testing.T) {
	t.Parallel()
	s := adapters.NewAnchorSealer("/nonexistent/bit-anchor", "00")
	if _, _, _, _, err := s.Seal(context.Background(), nil); err == nil {
		t.Fatal("boş içerik reddedilmeli")
	}
}

func TestAnchorSealer_InvalidSignatureFormat(t *testing.T) {
	t.Parallel()
	s := adapters.NewAnchorSealer("/nonexistent/bit-anchor", "00")
	if _, err := s.Verify(context.Background(), "short", "short", "short"); err == nil {
		t.Fatal("geçersiz biçim reddedilmeli")
	}
}

// jsonUnmarshal — küçük yardımcı (test bağımlılığı minimum).
func jsonUnmarshal(data []byte, v any) error {
	return json.Unmarshal(data, v)
}
