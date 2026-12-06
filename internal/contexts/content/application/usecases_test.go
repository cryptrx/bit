package application_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/cryptrx/bit/internal/contexts/content/application"
	"github.com/cryptrx/bit/internal/contexts/content/domain"
	"github.com/cryptrx/bit/internal/platform/events"
)

type memArticles struct {
	byID map[string]domain.Article
	next int
}

func newArticles() *memArticles { return &memArticles{byID: map[string]domain.Article{}, next: 1} }

func (r *memArticles) Create(_ context.Context, a domain.Article) (string, error) {
	id := "art-" + string(rune('0'+r.next))
	r.next++
	a.ID = id
	r.byID[id] = a
	return id, nil
}

func (r *memArticles) Get(_ context.Context, id string) (domain.Article, error) {
	a, ok := r.byID[id]
	if !ok {
		return domain.Article{}, errors.New("yok")
	}
	return a, nil
}

func (r *memArticles) GetBySlug(_ context.Context, slug string, locale domain.Locale) (domain.Article, error) {
	for _, a := range r.byID {
		if a.Slug == slug && a.Locale == locale {
			return a, nil
		}
	}
	return domain.Article{}, errors.New("yok")
}

func (r *memArticles) Update(_ context.Context, a domain.Article) error {
	r.byID[a.ID] = a
	return nil
}

func (r *memArticles) ListPublished(_ context.Context, locale domain.Locale, limit int) ([]domain.Article, error) {
	var out []domain.Article
	for _, a := range r.byID {
		if a.State == domain.ArticlePublished && a.Locale == locale {
			out = append(out, a)
		}
	}
	return out, nil
}

func (r *memArticles) SlugExists(_ context.Context, slug string, locale domain.Locale) (bool, error) {
	for _, a := range r.byID {
		if a.Slug == slug && a.Locale == locale {
			return true, nil
		}
	}
	return false, nil
}

type memEv struct{ got []events.Event }

func (e *memEv) Publish(_ context.Context, evs ...events.Event) error {
	e.got = append(e.got, evs...)
	return nil
}

type tx struct {
	a  application.ArticleRepository
	ev application.EventPublisher
}

func (x tx) Articles() application.ArticleRepository { return x.a }
func (x tx) Events() application.EventPublisher      { return x.ev }

type uow struct{ t tx }

func (u uow) Do(ctx context.Context, fn func(context.Context, application.Tx) error) error {
	return fn(ctx, u.t)
}

type clock struct{}

func (clock) Now() time.Time { return time.Date(2026, 4, 1, 9, 0, 0, 0, time.UTC) }

func TestCreateArticle_Draft(t *testing.T) {
	t.Parallel()
	repo, ev := newArticles(), &memEv{}
	uc := application.NewCreateArticle(uow{t: tx{a: repo, ev: ev}}, clock{})

	dto, err := uc.Execute(context.Background(), application.CreateInput{
		Slug: "mobbing-nedir", Locale: "tr", Title: "Mobbing Nedir?",
		Summary: "Kısa özet", Body: "Uzun gövde metni", AuthorID: "a1",
		Tags: []string{"Hukuk", "Psikoloji"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if dto.State != "draft" || dto.Slug != "mobbing-nedir" {
		t.Fatalf("dto: %+v", dto)
	}
	if len(ev.got) != 0 {
		t.Fatal("taslakta olay yayınlanmamalı")
	}
}

func TestCreateArticle_Published(t *testing.T) {
	t.Parallel()
	repo, ev := newArticles(), &memEv{}
	uc := application.NewCreateArticle(uow{t: tx{a: repo, ev: ev}}, clock{})

	dto, err := uc.Execute(context.Background(), application.CreateInput{
		Slug: "rehber", Locale: "tr", Title: "Rehber", Body: "gövde", Publish: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if dto.State != "published" || dto.PublishedAt == nil {
		t.Fatalf("dto: %+v", dto)
	}
	if len(ev.got) != 1 || ev.got[0].Type != "content.ArticlePublished" {
		t.Fatalf("olay: %+v", ev.got)
	}
}

func TestCreateArticle_SlugConflictAndLocale(t *testing.T) {
	t.Parallel()
	repo := newArticles()
	uc := application.NewCreateArticle(uow{t: tx{a: repo, ev: &memEv{}}}, clock{})

	in := application.CreateInput{Slug: "ayni", Locale: "tr", Title: "T", Body: "b"}
	if _, err := uc.Execute(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	// aynı slug aynı dil → çakışma
	if _, err := uc.Execute(context.Background(), in); !errors.Is(err, domain.ErrSlugTaken) {
		t.Fatalf("slug çakışması: %v", err)
	}
	// geçersiz dil
	if _, err := uc.Execute(context.Background(), application.CreateInput{Slug: "x", Locale: "de", Title: "t", Body: "b"}); !errors.Is(err, domain.ErrUnknownLocale) {
		t.Fatalf("dil: %v", err)
	}
	// geçersiz slug
	if _, err := uc.Execute(context.Background(), application.CreateInput{Slug: "kötü slug", Locale: "tr", Title: "t", Body: "b"}); !errors.Is(err, domain.ErrInvalidSlug) {
		t.Fatalf("slug: %v", err)
	}
}

func TestPublishArticle(t *testing.T) {
	t.Parallel()
	repo, ev := newArticles(), &memEv{}
	create := application.NewCreateArticle(uow{t: tx{a: repo, ev: ev}}, clock{})
	publish := application.NewPublishArticle(uow{t: tx{a: repo, ev: ev}}, clock{})

	draft, _ := create.Execute(context.Background(), application.CreateInput{
		Slug: "taslak", Locale: "tr", Title: "T", Body: "b",
	})
	published, err := publish.Execute(context.Background(), draft.ID)
	if err != nil || published.State != "published" {
		t.Fatalf("yayın: %v %+v", err, published)
	}
	// ikinci yayın hata (zaten published → published geçişi yok)
	if _, err := publish.Execute(context.Background(), draft.ID); !errors.Is(err, domain.ErrInvalidState) {
		t.Fatalf("çift yayın: %v", err)
	}
}

func TestListPublished(t *testing.T) {
	t.Parallel()
	repo := newArticles()
	uc := application.NewCreateArticle(uow{t: tx{a: repo, ev: &memEv{}}}, clock{})
	list := application.NewListPublished(repo)

	// biri yayında, biri taslak
	_, _ = uc.Execute(context.Background(), application.CreateInput{
		Slug: "yayinda", Locale: "tr", Title: "Y", Body: "b", Publish: true,
	})
	_, _ = uc.Execute(context.Background(), application.CreateInput{
		Slug: "taslak", Locale: "tr", Title: "T", Body: "b",
	})

	out, err := list.Execute(context.Background(), 0, 10)
	if err != nil || len(out) != 1 || out[0].Slug != "yayinda" {
		t.Fatalf("liste: %v %+v", err, out)
	}
}
