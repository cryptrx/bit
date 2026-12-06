package receipt

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestGenerateSample — doğrulama için örnek PDF üretir (testdata/makbuz.pdf).
func TestGenerateSample(t *testing.T) {
	pdf := PDF(Donation{
		ReceiptNo: "RCP-2026-000042", Campaign: "Afet Fonu", AmountMinor: 125000,
		Currency: "TRY", DonorName: "Zeynep Yılmaz", ProviderRef: "iyz-test-42",
		CreatedAt: time.Date(2026, 5, 1, 14, 30, 0, 0, time.UTC),
	})
	path := filepath.Join("testdata", "makbuz.pdf")
	if err := os.WriteFile(path, pdf, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Logf("yazıldı: %s (%d bayt)", path, len(pdf))
}
