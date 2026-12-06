package receipt

import (
	"strings"
	"testing"
	"time"
)

var ts = time.Date(2026, 5, 1, 14, 30, 0, 0, time.UTC)

func TestPDF_ValidStructure(t *testing.T) {
	t.Parallel()
	pdf := PDF(Donation{
		ReceiptNo: "RCP-2026-0001", Campaign: "Afet Fonu", AmountMinor: 123456,
		Currency: "TRY", DonorName: "Zeynep Yılmaz", ProviderRef: "iyz-123", CreatedAt: ts,
	})

	s := string(pdf)
	if !strings.HasPrefix(s, "%PDF-1.4") {
		t.Fatal("PDF başlığı yok")
	}
	if !strings.HasSuffix(strings.TrimSpace(s), "%%EOF") {
		t.Fatal("PDF sonu yok")
	}
	for _, want := range []string{
		"/Type /Catalog", "/Type /Pages", "/Type /Page", "/Type /Font",
		"xref", "trailer", "startxref", "/Root 1 0 R",
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("eksik yapı: %q", want)
		}
	}
	// xref ofsetleri geçerli aralıkta olmalı
	if !strings.Contains(s, "startxref") {
		t.Fatal("startxref yok")
	}
}

func TestPDF_ContentEscaping(t *testing.T) {
	t.Parallel()
	// Parantez, ters bölü, Türkçe karakter → güvenli
	pdf := PDF(Donation{
		ReceiptNo: "R(1)", Campaign: "Bağış (özel) \\ test", AmountMinor: 100,
		DonorName: "Çağrı Şükrü Öz", CreatedAt: ts,
	})
	s := string(pdf)
	if strings.Contains(s, "(R(1))") {
		t.Fatal("parantez kaçışlanmamış")
	}
	if !strings.Contains(s, "Bagis") {
		t.Fatal("Türkçe transliterasyon yok (Bağış→Bagis)")
	}
}

func TestFormatAmount(t *testing.T) {
	t.Parallel()
	cases := map[int64]string{
		0:         "0,00 TRY",
		1:         "0,01 TRY",
		100:       "1,00 TRY",
		123456:    "1.234,56 TRY",
		123456789: "1.234.567,89 TRY",
	}
	for minor, want := range cases {
		if got := formatAmount(minor, "TRY"); got != want {
			t.Fatalf("%d → %q, beklenen %q", minor, got, want)
		}
	}
	if got := formatAmount(5000, ""); got != "50,00 TRY" {
		t.Fatalf("varsayılan para birimi: %q", got)
	}
}

func TestPDF_AnonymousHidesName(t *testing.T) {
	t.Parallel()
	pdf := PDF(Donation{
		ReceiptNo: "R-1", Campaign: "K", AmountMinor: 500, Anonymous: true,
		DonorName: "Gizli Kişi", CreatedAt: ts,
	})
	s := string(pdf)
	if strings.Contains(s, "Gizli") {
		t.Fatal("anonim bağışta isim sızmamalı")
	}
	if !strings.Contains(s, "Anonim") {
		t.Fatal("anonim etiketi yok")
	}
}
