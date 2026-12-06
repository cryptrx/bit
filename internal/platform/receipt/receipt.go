// Package receipt — bağış makbuzu PDF üretici.
//
// Bağımlılıksız, minimal PDF 1.4 yazıcı: Türkçe metin WinAnsi yerine
// ASCII-güvenli dönüşümle yazılır (kritik alanlar: tutar, tarih, makbuz no).
// Üretimde tam Türkçe için gömülü TTF eklenebilir (bkz. not).
package receipt

import (
	"bytes"
	"fmt"
	"strings"
	"time"
)

// Donation — makbuz verisi.
type Donation struct {
	ReceiptNo   string
	Campaign    string
	AmountMinor int64
	Currency    string
	DonorName   string
	Anonymous   bool
	ProviderRef string
	CreatedAt   time.Time
}

// PDF — makbuz PDF'i üretir.
func PDF(d Donation) []byte {
	var content bytes.Buffer

	// Sayfa: A4 595x842 pt. Koordinatlar sol-alt orijinli.
	y := 780.0
	line := func(size float64, text string) {
		fmt.Fprintf(&content, "BT /F1 %.1f Tf 60 %.1f Td (%s) Tj ET\n", size, y, escape(text))
		y -= size * 1.6
	}

	line(20, "MOBBING DESTEK PLATFORMU")
	line(10, "Bagis Makbuzu / Donation Receipt")
	y -= 12

	line(12, "Makbuz No: "+d.ReceiptNo)
	line(10, "Tarih: "+d.CreatedAt.Format("02.01.2006 15:04"))
	y -= 8

	line(12, "Kampanya: "+d.Campaign)
	if d.Anonymous || d.DonorName == "" {
		line(10, "Bagisci: Anonim")
	} else {
		line(10, "Bagisci: "+d.DonorName)
	}
	y -= 8

	line(16, "TUTAR: "+formatAmount(d.AmountMinor, d.Currency))
	y -= 16

	line(9, "Odeme Referansi: "+d.ProviderRef)
	y -= 20

	line(8, "Bu makbuz elektronik olarak uretilmistir.")
	line(8, "Dogrulama icin makbuz numarasini kullanin.")
	y -= 20
	line(7, "KVKK: Bu belge kisisel veri icerir; yetkisiz paylasmayin.")

	pageContent := content.String()
	stream := compressOrRaw(pageContent)

	// PDF yapısı
	var pdf bytes.Buffer
	offsets := make([]int, 6)
	write := func(s string) {
		pdf.WriteString(s)
	}

	write("%PDF-1.4\n")

	// obj 1: katalog
	offsets[1] = pdf.Len()
	write("1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n")

	// obj 2: sayfalar
	offsets[2] = pdf.Len()
	write("2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n")

	// obj 3: sayfa
	offsets[3] = pdf.Len()
	write("3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] ")
	write("/Resources << /Font << /F1 5 0 R >> >> /Contents 4 0 R >>\nendobj\n")

	// obj 4: içerik akışı
	offsets[4] = pdf.Len()
	fmt.Fprintf(&pdf, "4 0 obj\n<< /Length %d >>\nstream\n", len(stream))
	pdf.WriteString(stream)
	write("\nendstream\nendobj\n")

	// obj 5: font (Helvetica, WinAnsi)
	offsets[5] = pdf.Len()
	write("5 0 obj\n<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>\nendobj\n")

	// xref
	xrefPos := pdf.Len()
	write("xref\n0 6\n")
	write("0000000000 65535 f \n")
	for i := 1; i <= 5; i++ {
		fmt.Fprintf(&pdf, "%010d 00000 n \n", offsets[i])
	}
	fmt.Fprintf(&pdf, "trailer\n<< /Size 6 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", xrefPos)

	return pdf.Bytes()
}

// formatAmount — kuruş → "1.234,56 TRY".
func formatAmount(minor int64, currency string) string {
	if currency == "" {
		currency = "TRY"
	}
	whole := minor / 100
	frac := minor % 100
	s := fmt.Sprintf("%d,%02d %s", whole, frac, currency)
	return groupThousands(s)
}

// groupThousands — 1234567,89 → 1.234.567,89 (TR biçimi).
func groupThousands(s string) string {
	comma := strings.Index(s, ",")
	if comma < 0 {
		return s
	}
	intPart := s[:comma]
	rest := s[comma:]
	var out strings.Builder
	for i, c := range intPart {
		if i > 0 && (len(intPart)-i)%3 == 0 {
			out.WriteByte('.')
		}
		out.WriteRune(c)
	}
	return out.String() + rest
}

// escape — PDF literal string kaçışı (parantez ve ters bölü).
func escape(s string) string {
	var out strings.Builder
	for _, r := range s {
		switch r {
		case '\\':
			out.WriteString(`\\`)
		case '(':
			out.WriteString(`\(`)
		case ')':
			out.WriteString(`\)`)
		case '\n', '\r':
			out.WriteByte(' ')
		default:
			if r < 32 || r > 126 {
				// ASCII dışı (Türkçe karakter) → yaklaşık transliterasyon
				out.WriteString(transliterate(r))
				continue
			}
			out.WriteRune(r)
		}
	}
	return out.String()
}

// transliterate — Türkçe karakterleri ASCII'ye indirger (gömülü font olmadan).
func transliterate(r rune) string {
	switch r {
	case 'ç', 'Ç':
		return "c"
	case 'ğ', 'Ğ':
		return "g"
	case 'ı', 'İ':
		return "i"
	case 'ö', 'Ö':
		return "o"
	case 'ş', 'Ş':
		return "s"
	case 'ü', 'Ü':
		return "u"
	default:
		if r > 126 {
			return "?"
		}
		return string(r)
	}
}

// compressOrRaw — şimdilik ham (sıkıştırma opsiyonel; PDF geçerliliği için gerekmez).
func compressOrRaw(s string) string { return s }
