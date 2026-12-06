// Package domain — content bağlamının çekirdek kuralları.
// Rehber/makale yayını, çeviri, yayın durumu.
package domain

import (
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/cryptrx/bit/internal/platform/events"
)

// Domain hataları.
var (
	ErrInvalidSlug   = errors.New("geçersiz slug (küçük harf, sayı, tire)")
	ErrEmptyTitle    = errors.New("başlık boş olamaz")
	ErrEmptyBody     = errors.New("gövde boş olamaz")
	ErrInvalidState  = errors.New("geçersiz yayın durumu")
	ErrUnknownLocale = errors.New("desteklenmeyen dil")
	ErrSlugTaken     = errors.New("slug zaten kullanılıyor")
)

var slugRe = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// ArticleState — yayın durumu.
type ArticleState string

// Yayın durumları.
const (
	ArticleDraft     ArticleState = "draft"
	ArticlePublished ArticleState = "published"
	ArticleArchived  ArticleState = "archived"
)

var articleTransitions = map[ArticleState]map[ArticleState]bool{
	ArticleDraft:     {ArticlePublished: true, ArticleArchived: true},
	ArticlePublished: {ArticleArchived: true, ArticleDraft: true}, // geri çekme
	ArticleArchived:  {},
}

// Kısa açıklama: makale yaşam döngüsü.
func (s ArticleState) canGoTo(next ArticleState) bool { return articleTransitions[s][next] }

// Locale — dil.
type Locale string

// Desteklenen diller.
const (
	LocaleTR Locale = "tr"
	LocaleEN Locale = "en"
)

// ParseLocale — metinden dil.
func ParseLocale(raw string) (Locale, error) {
	switch Locale(strings.ToLower(strings.TrimSpace(raw))) {
	case LocaleTR:
		return LocaleTR, nil
	case LocaleEN:
		return LocaleEN, nil
	default:
		return "", ErrUnknownLocale
	}
}

// Article — makale aggregate kökü.
type Article struct {
	ID          string
	Slug        string
	Locale      Locale
	Title       string
	Summary     string
	Body        string
	State       ArticleState
	AuthorID    string
	Tags        []string
	PublishedAt *time.Time
	CreatedAt   time.Time
}

// Sınırlar.
const (
	MaxTitle   = 200
	MaxSummary = 500
	MaxBody    = 100_000
	MaxTags    = 8
)

// NewArticle — yeni makale (taslak).
func NewArticle(slug string, locale Locale, title, summary, body, authorID string, tags []string, now time.Time) (Article, error) {
	cleanSlug := strings.ToLower(strings.TrimSpace(slug))
	if !slugRe.MatchString(cleanSlug) {
		return Article{}, ErrInvalidSlug
	}
	cleanTitle := strings.TrimSpace(title)
	if cleanTitle == "" {
		return Article{}, ErrEmptyTitle
	}
	if len(cleanTitle) > MaxTitle {
		cleanTitle = cleanTitle[:MaxTitle]
	}
	cleanBody := strings.TrimSpace(body)
	if cleanBody == "" {
		return Article{}, ErrEmptyBody
	}
	if len(cleanBody) > MaxBody {
		cleanBody = cleanBody[:MaxBody]
	}
	cleanSummary := strings.TrimSpace(summary)
	if len(cleanSummary) > MaxSummary {
		cleanSummary = cleanSummary[:MaxSummary]
	}

	cleanTags := make([]string, 0, len(tags))
	for _, t := range tags {
		t = strings.ToLower(strings.TrimSpace(t))
		if t != "" && len(cleanTags) < MaxTags {
			cleanTags = append(cleanTags, t)
		}
	}

	return Article{
		Slug:      cleanSlug,
		Locale:    locale,
		Title:     cleanTitle,
		Summary:   cleanSummary,
		Body:      cleanBody,
		State:     ArticleDraft,
		AuthorID:  authorID,
		Tags:      cleanTags,
		CreatedAt: now.UTC(),
	}, nil
}

// Publish — makaleyi yayınla.
func (a *Article) Publish(now time.Time) error {
	if !a.State.canGoTo(ArticlePublished) {
		return ErrInvalidState
	}
	a.State = ArticlePublished
	t := now.UTC()
	a.PublishedAt = &t
	return nil
}

// Unpublish — yayından çek (taslağa döner).
func (a *Article) Unpublish() error {
	if !a.State.canGoTo(ArticleDraft) {
		return ErrInvalidState
	}
	a.State = ArticleDraft
	a.PublishedAt = nil
	return nil
}

// Archive — arşivle.
func (a *Article) Archive() error {
	if !a.State.canGoTo(ArticleArchived) {
		return ErrInvalidState
	}
	a.State = ArticleArchived
	return nil
}

// Update — başlık/gövde güncelle (yalnız taslakta).
func (a *Article) Update(title, summary, body string) error {
	if a.State != ArticleDraft {
		return ErrInvalidState
	}
	if t := strings.TrimSpace(title); t != "" {
		if len(t) > MaxTitle {
			t = t[:MaxTitle]
		}
		a.Title = t
	}
	if b := strings.TrimSpace(body); b != "" {
		if len(b) > MaxBody {
			b = b[:MaxBody]
		}
		a.Body = b
	}
	a.Summary = strings.TrimSpace(summary)
	if len(a.Summary) > MaxSummary {
		a.Summary = a.Summary[:MaxSummary]
	}
	return nil
}

// ReadingMinutes — ~200 kelime/dk okuma süresi.
func (a Article) ReadingMinutes() int {
	words := len(strings.Fields(a.Body))
	mins := words / 200
	if mins < 1 {
		return 1
	}
	return mins
}

// --- Olaylar ---

// ArticlePublishedEvent — makale yayınlandı.
func ArticlePublishedEvent(a Article) events.Event {
	return events.New("content.ArticlePublished", a.ID, map[string]string{
		"slug":   a.Slug,
		"locale": string(a.Locale),
	})
}
