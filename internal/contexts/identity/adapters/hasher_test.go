package adapters_test

import (
	"testing"

	"github.com/cryptrx/bit/internal/contexts/identity/adapters"
)

func TestArgon2Hasher_RoundTrip(t *testing.T) {
	t.Parallel()
	h := adapters.NewArgon2Hasher()

	hash, err := h.Hash("CorrectHorseBattery")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	if hash == "CorrectHorseBattery" {
		t.Fatal("parola düz metin saklanmamalı")
	}

	ok, err := h.Verify("CorrectHorseBattery", hash)
	if err != nil || !ok {
		t.Fatalf("doğru parola doğrulanmalı: ok=%v err=%v", ok, err)
	}

	bad, err := h.Verify("WrongPassword123", hash)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if bad {
		t.Fatal("yanlış parola reddedilmeli")
	}
}

func TestArgon2Hasher_SaltIsRandom(t *testing.T) {
	t.Parallel()
	h := adapters.NewArgon2Hasher()
	a, _ := h.Hash("SamePassword123")
	b, _ := h.Hash("SamePassword123")
	if a == b {
		t.Fatal("aynı parola farklı tuzla farklı hash üretmeli")
	}
}

func TestArgon2Hasher_InvalidHash(t *testing.T) {
	t.Parallel()
	h := adapters.NewArgon2Hasher()
	if _, err := h.Verify("x", "not-a-valid-hash"); err == nil {
		t.Fatal("geçersiz hash hata vermeli")
	}
}
