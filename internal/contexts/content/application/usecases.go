// Package application — content bağlamının use case'leri ve portları.
package application

import (
	"context"
	"time"

	"github.com/cryptrx/bit/internal/contexts/content/domain"
	"github.com/cryptrx/bit/internal/platform/events"
)

// Portlar.

// ArticleRepository — makale saklama.
type ArticleRepository interface {
	Create(ctx context.Context, a domain.Article) (string, error)
	Get(ctx context.Context, id string) (domain.Article, error)
	GetBySlug(ctx context.Context, slug string, locale domain.Locale) (domain.Article, error)
	Update(ctx context.Context, a domain.Article) error
	ListPublished(ctx context.Context, locale domain.Locale, limit int) ([]domain.Article, error)
	SlugExists(ctx context.Context, slug string, locale domain.Locale) (bool, error)
}

// Clock — saat.
type Clock interface{ Now() time.Time }

// EventPublisher — outbox.
type EventPublisher = events.Publisher

// Tx — transaction içi depolar.
type Tx interface {
	Articles() ArticleRepository
	Events() EventPublisher
}

// UnitOfWork — transaction.
type UnitOfWork interface {
	Do(ctx context.Context, fn func(ctx context.Context, tx Tx) error) error
}

// systemClock — gerçek saat.
type systemClock struct{}

func (systemClock) Now() time.Time { return time.Now().UTC() }

// NewClock — varsayılan.
func NewClock() Clock { return systemClock{} }

// ArticleDTO — makale görünümü.
type ArticleDTO struct {
	ID             string     `json:"id"`
	Slug           string     `json:"slug"`
	Locale         string     `json:"locale"`
	Title          string     `json:"title"`
	Summary        string     `json:"summary"`
	State          string     `json:"state"`
	Tags           []string   `json:"tags"`
	ReadingMinutes int        `json:"reading_minutes"`
	PublishedAt    *time.Time `json:"published_at,omitempty"`
}

func toDTO(a domain.Article) ArticleDTO {
	return ArticleDTO{ID: a.ID, Slug: a.Slug, Locale: string(a.Locale), Title: a.Title,
		Summary: a.Summary, State: string(a.State), Tags: a.Tags,
		ReadingMinutes: a.ReadingMinutes(), PublishedAt: a.PublishedAt}
}

// --- CreateArticle ---

// CreateInput — makale oluşturma.
type CreateInput struct {
	Slug     string
	Locale   string
	Title    string
	Summary  string
	Body     string
	AuthorID string
	Tags     []string
	Publish  bool
}

// CreateArticle — makale oluşturur (istenirse yayınlar).
type CreateArticle struct {
	uow   UnitOfWork
	clock Clock
}

// NewCreateArticle — enjeksiyon.
func NewCreateArticle(uow UnitOfWork, clock Clock) *CreateArticle {
	return &CreateArticle{uow: uow, clock: clock}
}

// Execute — oluşturur.
func (uc *CreateArticle) Execute(ctx context.Context, in CreateInput) (ArticleDTO, error) {
	locale, err := domain.ParseLocale(in.Locale)
	if err != nil {
		return ArticleDTO{}, err
	}
	article, err := domain.NewArticle(in.Slug, locale, in.Title, in.Summary, in.Body, in.AuthorID, in.Tags, uc.clock.Now())
	if err != nil {
		return ArticleDTO{}, err
	}
	if in.Publish {
		if pubErr := article.Publish(uc.clock.Now()); pubErr != nil {
			return ArticleDTO{}, pubErr
		}
	}

	err = uc.uow.Do(ctx, func(ctx context.Context, tx Tx) error {
		exists, existsErr := tx.Articles().SlugExists(ctx, article.Slug, article.Locale)
		if existsErr != nil {
			return existsErr
		}
		if exists {
			return domain.ErrSlugTaken
		}
		id, createErr := tx.Articles().Create(ctx, article)
		if createErr != nil {
			return createErr
		}
		article.ID = id
		if in.Publish {
			return tx.Events().Publish(ctx, domain.ArticlePublishedEvent(article))
		}
		return nil
	})
	if err != nil {
		return ArticleDTO{}, err
	}
	return toDTO(article), nil
}

// --- PublishArticle ---

// PublishArticle — taslağı yayınlar.
type PublishArticle struct {
	uow   UnitOfWork
	clock Clock
}

// NewPublishArticle — enjeksiyon.
func NewPublishArticle(uow UnitOfWork, clock Clock) *PublishArticle {
	return &PublishArticle{uow: uow, clock: clock}
}

// Execute — yayınlar.
func (uc *PublishArticle) Execute(ctx context.Context, id string) (ArticleDTO, error) {
	var out domain.Article
	err := uc.uow.Do(ctx, func(ctx context.Context, tx Tx) error {
		article, getErr := tx.Articles().Get(ctx, id)
		if getErr != nil {
			return getErr
		}
		if pubErr := article.Publish(uc.clock.Now()); pubErr != nil {
			return pubErr
		}
		if updateErr := tx.Articles().Update(ctx, article); updateErr != nil {
			return updateErr
		}
		out = article
		return tx.Events().Publish(ctx, domain.ArticlePublishedEvent(article))
	})
	if err != nil {
		return ArticleDTO{}, err
	}
	return toDTO(out), nil
}

// --- ListPublished ---

// ListPublished — yayınlanmış makaleler (genel).
type ListPublished struct {
	repo ArticleRepository
}

// NewListPublished — enjeksiyon.
func NewListPublished(repo ArticleRepository) *ListPublished { return &ListPublished{repo: repo} }

// Execute — listeler.
func (uc *ListPublished) Execute(ctx context.Context, locale, limit int) ([]ArticleDTO, error) {
	_ = locale
	l, err := domain.ParseLocale("tr")
	if err != nil {
		return nil, err
	}
	articles, err := uc.repo.ListPublished(ctx, l, limit)
	if err != nil {
		return nil, err
	}
	out := make([]ArticleDTO, 0, len(articles))
	for _, a := range articles {
		out = append(out, toDTO(a))
	}
	return out, nil
}
