package domain_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/cryptrx/bit/internal/contexts/content/domain"
)

var now = time.Date(2026, 4, 1, 9, 0, 0, 0, time.UTC)

func TestNewArticle_Validation(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		slug    string
		title   string
		body    string
		wantErr error
	}{
		{"boş slug", "", "t", "b", domain.ErrInvalidSlug},
		// büyük harf slug normalize edilir (hata değil) — ayrı testte doğrulanır
		{"boşluk slug", "a b", "t", "b", domain.ErrInvalidSlug},
		{"alt çizgi slug", "a_b", "t", "b", domain.ErrInvalidSlug},
		{"boş başlık", "ok-slug", "  ", "b", domain.ErrEmptyTitle},
		{"boş gövde", "ok-slug", "t", "  ", domain.ErrEmptyBody},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := domain.NewArticle(tc.slug, domain.LocaleTR, tc.title, "", tc.body, "a1", nil, now)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("beklenen %v, bulunan %v", tc.wantErr, err)
			}
		})
	}

	// geçerli slug biçimleri
	for _, s := range []string{"a", "a-b", "mobbing-nedir-2026", "x1-y2"} {
		if _, err := domain.NewArticle(s, domain.LocaleTR, "t", "", "b", "a", nil, now); err != nil {
			t.Fatalf("%q: %v", s, err)
		}
	}
}

func TestNewArticle_Normalisation(t *testing.T) {
	t.Parallel()
	a, err := domain.NewArticle("  MOBBING-NEDIR  ", domain.LocaleTR, "  Başlık  ", "  özet  ", "  gövde  ", "a1",
		[]string{"Hukuk", " hukuk ", "", "Psikoloji"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if a.Slug != "mobbing-nedir" {
		t.Fatalf("slug normalize: %q", a.Slug)
	}
	if a.Title != "Başlık" || a.Summary != "özet" || a.Body != "gövde" {
		t.Fatalf("trim: %+v", a)
	}
	// tag: lowercase + boş at + sınır 8
	if len(a.Tags) != 3 || a.Tags[0] != "hukuk" {
		t.Fatalf("etiketler: %+v", a.Tags)
	}
	if a.State != domain.ArticleDraft {
		t.Fatalf("durum: %s", a.State)
	}
}

func TestArticle_Lifecycle(t *testing.T) {
	t.Parallel()
	a, _ := domain.NewArticle("x", domain.LocaleTR, "B", "", "gövde", "a1", nil, now)

	// taslakta yayınla
	if err := a.Publish(now); err != nil {
		t.Fatal(err)
	}
	if a.State != domain.ArticlePublished || a.PublishedAt == nil {
		t.Fatalf("yayın: %+v", a)
	}
	// yayınlanmış güncellenemez
	if err := a.Update("yeni", "", "yeni gövde"); !errors.Is(err, domain.ErrInvalidState) {
		t.Fatalf("yayında güncelleme: %v", err)
	}
	// geri çek
	if err := a.Unpublish(); err != nil {
		t.Fatal(err)
	}
	if a.PublishedAt != nil {
		t.Fatal("geri çekmede PublishedAt temizlenmeli")
	}
	// taslakta güncelle
	if err := a.Update("Yeni Başlık", "öz", "yeni gövde"); err != nil {
		t.Fatalf("güncelleme: %v", err)
	}
	// arşivle
	if err := a.Archive(); err != nil {
		t.Fatal(err)
	}
	// arşivden çıkış yok
	if err := a.Publish(now); !errors.Is(err, domain.ErrInvalidState) {
		t.Fatalf("arşivden yayın: %v", err)
	}
}

func TestReadingMinutes(t *testing.T) {
	t.Parallel()
	short, _ := domain.NewArticle("s", domain.LocaleTR, "t", "", "kısa metin", "a", nil, now)
	if short.ReadingMinutes() != 1 {
		t.Fatalf("kısa: %d", short.ReadingMinutes())
	}
	long, _ := domain.NewArticle("l", domain.LocaleTR, "t", "", strings.Repeat("kelime ", 1000), "a", nil, now)
	if long.ReadingMinutes() != 5 {
		t.Fatalf("uzun: %d", long.ReadingMinutes())
	}
}

func TestParseLocale(t *testing.T) {
	t.Parallel()
	for _, s := range []string{"tr", "TR", " en "} {
		if _, err := domain.ParseLocale(s); err != nil {
			t.Fatalf("%q: %v", s, err)
		}
	}
	if _, err := domain.ParseLocale("de"); !errors.Is(err, domain.ErrUnknownLocale) {
		t.Fatal("desteklenmeyen dil kabul edildi")
	}
}
