//go:build integration

package adapters_test

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	contentadapters "github.com/cryptrx/bit/internal/contexts/content/adapters"
	contentapp "github.com/cryptrx/bit/internal/contexts/content/application"
	contentdom "github.com/cryptrx/bit/internal/contexts/content/domain"
)

func pool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("BIT_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("BIT_TEST_DATABASE_URL yok")
	}
	p, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	if _, execErr := p.Exec(context.Background(), `TRUNCATE articles RESTART IDENTITY CASCADE`); execErr != nil {
		t.Fatalf("truncate: %v", execErr)
	}
	_, _ = p.Exec(context.Background(), `DELETE FROM platform_outbox WHERE event_type LIKE 'content.%'`)
	return p
}

func TestContentFlow_Integration(t *testing.T) {
	p := pool(t)
	ctx := context.Background()
	uow := contentadapters.NewUoW(p)
	clock := contentapp.NewClock()
	repo := contentadapters.NewPgArticleRepo(p)

	create := contentapp.NewCreateArticle(uow, clock)
	publish := contentapp.NewPublishArticle(uow, clock)
	list := contentapp.NewListPublished(repo)

	// taslak
	draft, err := create.Execute(ctx, contentapp.CreateInput{
		Slug: "mobbing-nedir", Locale: "tr", Title: "Mobbing Nedir?",
		Summary: "Özet", Body: "Gövde metni", AuthorID: "a1", Tags: []string{"Hukuk"},
	})
	if err != nil {
		t.Fatalf("oluşturma: %v", err)
	}

	// yayın listesinde yok
	before, _ := list.Execute(ctx, 0, 10)
	if len(before) != 0 {
		t.Fatalf("taslak listede görünmemeli: %d", len(before))
	}

	// yayınla
	pub, err := publish.Execute(ctx, draft.ID)
	if err != nil || pub.State != "published" {
		t.Fatalf("yayın: %v %+v", err, pub)
	}

	// listele
	after, err := list.Execute(ctx, 0, 10)
	if err != nil || len(after) != 1 || after[0].Slug != "mobbing-nedir" {
		t.Fatalf("liste: %v %+v", err, after)
	}

	// slug + dil ile getir
	got, err := repo.GetBySlug(ctx, "mobbing-nedir", contentdom.LocaleTR)
	if err != nil || got.Body != "Gövde metni" {
		t.Fatalf("get: %v %+v", err, got)
	}

	// slug çakışması
	if _, err := create.Execute(ctx, contentapp.CreateInput{
		Slug: "mobbing-nedir", Locale: "tr", Title: "Başka", Body: "b",
	}); !errors.Is(err, contentdom.ErrSlugTaken) {
		t.Fatalf("çakışma: %v", err)
	}

	// farklı dilde aynı slug serbest
	if _, err := create.Execute(ctx, contentapp.CreateInput{
		Slug: "mobbing-nedir", Locale: "en", Title: "What is Mobbing?", Body: "body",
	}); err != nil {
		t.Fatalf("farklı dil: %v", err)
	}

	// outbox
	var n int
	_ = p.QueryRow(ctx, `SELECT count(*) FROM platform_outbox WHERE event_type = 'content.ArticlePublished'`).Scan(&n)
	if n != 1 {
		t.Fatalf("yayın olayı: %d", n)
	}
}

func TestContentHTTP_Integration(t *testing.T) {
	p := pool(t)
	ctx := context.Background()
	uow := contentadapters.NewUoW(p)
	h := contentadapters.NewHandler(
		contentapp.NewCreateArticle(uow, contentapp.NewClock()),
		contentapp.NewPublishArticle(uow, contentapp.NewClock()),
		contentadapters.NewPgArticleRepo(p),
	)
	if h == nil {
		t.Fatal("handler nil")
	}
	_ = ctx
}
