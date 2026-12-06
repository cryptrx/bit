// Package adapters — content bağlamı PostgreSQL deposu + UoW + HTTP.
package adapters

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/cryptrx/bit/internal/contexts/content/application"
	"github.com/cryptrx/bit/internal/contexts/content/domain"
	"github.com/cryptrx/bit/internal/platform/outbox"
)

type execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// PgArticleRepo — makale deposu.
type PgArticleRepo struct{ db execer }

// NewPgArticleRepo — havuzla.
func NewPgArticleRepo(pool *pgxpool.Pool) *PgArticleRepo { return &PgArticleRepo{db: pool} }

// Create — makale ekle.
func (r *PgArticleRepo) Create(ctx context.Context, a domain.Article) (string, error) {
	var id string
	err := r.db.QueryRow(ctx, `INSERT INTO articles
		(slug, locale, title, summary, body, state, author_id, tags, published_at, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING id::text`,
		a.Slug, string(a.Locale), a.Title, a.Summary, a.Body, string(a.State),
		a.AuthorID, a.Tags, a.PublishedAt, a.CreatedAt).Scan(&id)
	return id, err
}

// Get — id ile makale.
func (r *PgArticleRepo) Get(ctx context.Context, id string) (domain.Article, error) {
	const q = `SELECT id::text, slug, locale, title, summary, body, state, author_id, tags,
		published_at, created_at FROM articles WHERE id = $1`
	return scanArticle(r.db.QueryRow(ctx, q, id))
}

// GetBySlug — slug + dil ile makale.
func (r *PgArticleRepo) GetBySlug(ctx context.Context, slug string, locale domain.Locale) (domain.Article, error) {
	const q = `SELECT id::text, slug, locale, title, summary, body, state, author_id, tags,
		published_at, created_at FROM articles WHERE slug = $1 AND locale = $2`
	return scanArticle(r.db.QueryRow(ctx, q, slug, string(locale)))
}

// Update — makale güncelle (durum, zaman, içerik).
func (r *PgArticleRepo) Update(ctx context.Context, a domain.Article) error {
	_, err := r.db.Exec(ctx, `UPDATE articles SET title=$2, summary=$3, body=$4, state=$5, published_at=$6
		WHERE id=$1`, a.ID, a.Title, a.Summary, a.Body, string(a.State), a.PublishedAt)
	return err
}

// ListPublished — yayınlanmış makaleler.
func (r *PgArticleRepo) ListPublished(ctx context.Context, locale domain.Locale, limit int) ([]domain.Article, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := r.db.Query(ctx, `SELECT id::text, slug, locale, title, summary, body, state, author_id, tags,
		published_at, created_at FROM articles
		WHERE state = 'published' AND locale = $1 ORDER BY published_at DESC LIMIT $2`, string(locale), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Article
	for rows.Next() {
		var (
			a     domain.Article
			loc   string
			state string
		)
		if scanErr := rows.Scan(&a.ID, &a.Slug, &loc, &a.Title, &a.Summary, &a.Body, &state,
			&a.AuthorID, &a.Tags, &a.PublishedAt, &a.CreatedAt); scanErr != nil {
			return nil, scanErr
		}
		a.Locale, a.State = domain.Locale(loc), domain.ArticleState(state)
		out = append(out, a)
	}
	return out, rows.Err()
}

// SlugExists — slug + dil var mı?
func (r *PgArticleRepo) SlugExists(ctx context.Context, slug string, locale domain.Locale) (bool, error) {
	var exists bool
	err := r.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM articles WHERE slug=$1 AND locale=$2)`,
		slug, string(locale)).Scan(&exists)
	return exists, err
}

func scanArticle(row pgx.Row) (domain.Article, error) {
	var (
		a     domain.Article
		loc   string
		state string
	)
	err := row.Scan(&a.ID, &a.Slug, &loc, &a.Title, &a.Summary, &a.Body, &state,
		&a.AuthorID, &a.Tags, &a.PublishedAt, &a.CreatedAt)
	if err != nil {
		return domain.Article{}, fmt.Errorf("makale bulunamadı: %w", err)
	}
	a.Locale, a.State = domain.Locale(loc), domain.ArticleState(state)
	return a, nil
}

// UoW — content transaction.
type UoW struct{ pool *pgxpool.Pool }

// NewUoW — üretir.
func NewUoW(pool *pgxpool.Pool) *UoW { return &UoW{pool: pool} }

// Do — tek transaction.
func (u *UoW) Do(ctx context.Context, fn func(ctx context.Context, tx application.Tx) error) error {
	tx, err := u.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	adapter := contentTx{arts: &PgArticleRepo{db: tx}, ev: outbox.NewWithTx(tx)}
	if fnErr := fn(ctx, adapter); fnErr != nil {
		return fnErr
	}
	return tx.Commit(ctx)
}

type contentTx struct {
	arts application.ArticleRepository
	ev   application.EventPublisher
}

func (t contentTx) Articles() application.ArticleRepository { return t.arts }
func (t contentTx) Events() application.EventPublisher      { return t.ev }

// Handler — content HTTP katmanı.
type Handler struct {
	create  *application.CreateArticle
	publish *application.PublishArticle
	list    application.ArticleRepository
}

// NewHandler — enjeksiyon.
func NewHandler(create *application.CreateArticle, publish *application.PublishArticle,
	repo application.ArticleRepository) *Handler {
	return &Handler{create: create, publish: publish, list: repo}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func statusFor(err error) int {
	switch {
	case errors.Is(err, domain.ErrInvalidSlug),
		errors.Is(err, domain.ErrEmptyTitle),
		errors.Is(err, domain.ErrEmptyBody),
		errors.Is(err, domain.ErrUnknownLocale):
		return http.StatusBadRequest
	case errors.Is(err, domain.ErrSlugTaken):
		return http.StatusConflict
	case errors.Is(err, domain.ErrInvalidState):
		return http.StatusConflict
	default:
		return http.StatusInternalServerError
	}
}

// Create — POST /api/content/articles
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	const maxBody = 1 << 20
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	if err := r.ParseForm(); err != nil {
		writeErr(w, http.StatusBadRequest, "geçersiz form")
		return
	}
	dto, err := h.create.Execute(r.Context(), application.CreateInput{
		Slug: r.PostFormValue("slug"), Locale: r.PostFormValue("locale"),
		Title: r.PostFormValue("title"), Summary: r.PostFormValue("summary"),
		Body: r.PostFormValue("body"), AuthorID: r.PostFormValue("author_id"),
		Tags: r.PostForm["tags"], Publish: r.PostFormValue("publish") == "1",
	})
	if err != nil {
		writeErr(w, statusFor(err), err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, dto)
}

// Publish — POST /api/content/articles/{id}/publish
func (h *Handler) Publish(w http.ResponseWriter, r *http.Request) {
	dto, err := h.publish.Execute(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, statusFor(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, dto)
}

// List — GET /api/content/articles
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	articles, err := h.list.ListPublished(r.Context(), domain.LocaleTR, 20)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]application.ArticleDTO, 0, len(articles))
	for _, a := range articles {
		out = append(out, application.ArticleDTO{
			ID: a.ID, Slug: a.Slug, Locale: string(a.Locale), Title: a.Title,
			Summary: a.Summary, State: string(a.State), Tags: a.Tags,
			ReadingMinutes: a.ReadingMinutes(), PublishedAt: a.PublishedAt,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"count": len(out), "items": out})
}
