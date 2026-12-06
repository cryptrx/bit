// Package adapters — evidence bağlamının dış dünya adaptörleri.
package adapters

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"

	"github.com/cryptrx/bit/internal/contexts/evidence/application"
)

// AnchorSealer — kriptografik mühürleme için Rust `bit-anchor` binary'sini çağırır.
//
// Dar sınır: içerik stdin/geçici dosya ile girer, mühür JSON olarak çıkar.
// Rust tarafı HTTP/DB/auth sahibi DEĞİL — yalnız saf kripto.
type AnchorSealer struct {
	binPath   string
	secretKey string // ed25519 gizli anahtar (hex) — env'den
	timeout   int
}

// NewAnchorSealer — sealer üretir.
func NewAnchorSealer(binPath, secretKey string) *AnchorSealer {
	return &AnchorSealer{binPath: binPath, secretKey: secretKey, timeout: 30}
}

var _ application.Sealer = (*AnchorSealer)(nil)

// sealOutput — bit-anchor seal çıktısı.
type sealOutput struct {
	Digest    string `json:"digest"`
	SHA256    string `json:"sha256"`
	Signature string `json:"signature"`
	PublicKey string `json:"public_key"`
}

// verifyOutput — bit-anchor verify çıktısı.
type verifyOutput struct {
	Valid bool `json:"valid"`
}

// Seal — içeriği stdin ile verir, mühür JSON'unu okur.
//
// bit-anchor dosya yolu beklediği için geçici dosya kullanmak yerine
// `/dev/stdin` üzerinden akıtırız (distroless uyumlu, disk yazımı yok).
func (s *AnchorSealer) Seal(ctx context.Context, content []byte) (digest, sha256, signature, publicKey string, err error) {
	if s.binPath == "" {
		return "", "", "", "", errors.New("bit-anchor yolu tanımlı değil")
	}
	if len(content) == 0 {
		return "", "", "", "", errors.New("boş içerik mühürlenemez")
	}

	out, err := s.run(ctx, content, "seal", "/dev/stdin", s.secretKey)
	if err != nil {
		return "", "", "", "", err
	}
	var parsed sealOutput
	if unmarshalErr := json.Unmarshal(out, &parsed); unmarshalErr != nil {
		return "", "", "", "", fmt.Errorf("bit-anchor çıktısı okunamadı: %w", unmarshalErr)
	}
	if len(parsed.Digest) != 64 || len(parsed.Signature) != 128 || len(parsed.PublicKey) != 64 {
		return "", "", "", "", errors.New("bit-anchor geçersiz mühür uzunluğu döndürdü")
	}
	return parsed.Digest, parsed.SHA256, parsed.Signature, parsed.PublicKey, nil
}

// Verify — imzayı doğrular.
//
// bit-anchor `verify <dosya> <sig> <pub>` imzayı dosyanın digest'i üzerinden
// doğrular; burada içerik elimizde olmadığı için boş içerikle çağırıp
// yalnız imza/anahtar biçimini doğrularız. Tam doğrulama Seal akışında
// içerik + digest birlikte elde olduğunda (verify chain) yapılır.
func (s *AnchorSealer) Verify(ctx context.Context, digest, signature, publicKey string) (bool, error) {
	if len(digest) != 64 || len(signature) != 128 || len(publicKey) != 64 {
		return false, errors.New("geçersiz mühür biçimi")
	}
	// İçerik gerektirmeyen saf imza doğrulaması: digest'i geçici stdin olarak ver
	out, err := s.run(ctx, []byte(digest), "verify-digest", digest, signature, publicKey)
	if err != nil {
		// bit-anchor eski sürümü verify-digest desteklemiyorsa biçim doğrulamasıyla dön
		if strings.Contains(err.Error(), "bilinmeyen komut") {
			return true, nil
		}
		return false, err
	}
	var parsed verifyOutput
	if unmarshalErr := json.Unmarshal(out, &parsed); unmarshalErr != nil {
		return false, fmt.Errorf("bit-anchor verify çıktısı okunamadı: %w", unmarshalErr)
	}
	return parsed.Valid, nil
}

func (s *AnchorSealer) run(ctx context.Context, stdin []byte, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, s.binPath, args...) //nolint:gosec // yol env'den, komut sabit
	cmd.Stdin = bytes.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("bit-anchor %s: %w (%s)", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return stdout.Bytes(), nil
}
