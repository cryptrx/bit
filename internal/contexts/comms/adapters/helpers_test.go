//go:build integration

package adapters_test

import (
	"encoding/json"
	"os/exec"
)

// Yardımcılar — entegrasyon testleri için (build tag'siz, kullanılmasa da derlenir).

func execCommand(name string, args ...string) ([]byte, error) {
	return exec.Command(name, args...).Output()
}

func unmarshalJSON(data []byte, v any) error {
	return json.Unmarshal(data, v)
}
