// Package adapters — argon2 hash kodlama yardımcıları.
package adapters

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strings"
)

const saltLen = 16

// encodeHash — $argon2id$v=19$m=65536,t=1,p=4$<salt>$<hash>
func encodeHash(salt, hash []byte) string {
	b64 := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=19$m=65536,t=1,p=4$%s$%s",
		b64.EncodeToString(salt), b64.EncodeToString(hash))
}

func decodeHash(encoded string) (salt, hash []byte, err error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return nil, nil, fmt.Errorf("geçersiz hash formatı")
	}
	b64 := base64.RawStdEncoding
	salt, err = b64.DecodeString(parts[4])
	if err != nil {
		return nil, nil, err
	}
	hash, err = b64.DecodeString(parts[5])
	if err != nil {
		return nil, nil, err
	}
	return salt, hash, nil
}

func randomSalt() []byte {
	s := make([]byte, saltLen)
	if _, err := rand.Read(s); err != nil {
		panic(fmt.Sprintf("rastgele tuz üretilemedi: %v", err))
	}
	return s
}

func constantTimeEqual(a, b []byte) bool {
	return subtle.ConstantTimeCompare(a, b) == 1
}
