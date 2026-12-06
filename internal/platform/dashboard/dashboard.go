// Package dashboard — panel verisini hazırlayan sunucu tarafı sorgular.
//
// Kural: yalnız OKUMA. İş kuralı burada değil; yalnız görünüm için projeksiyon.
package dashboard

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Stats — panel KPI'ları.
type Stats struct {
	Pending      int
	Critical     int
	OpenCases    int
	TodayAppts   int
	SLAOverdue   int
	AvgTriageMin int
}

// TimelineRow — çizelge satırı (DB projeksiyonu).
type TimelineRow struct {
	OccurredAt time.Time
	EventType  string
	Aggregate  string
	Priority   string
	Payload    map[string]string
}

// Repo — salt-okunur panel deposu.
type Repo struct{ pool *pgxpool.Pool }

// New — repo üretir.
func New(pool *pgxpool.Pool) *Repo { return &Repo{pool: pool} }

// Stats — KPI'ları tek turda hesaplar (yoksa sıfır döner).
func (r *Repo) Stats(ctx context.Context, now time.Time) (Stats, error) {
	var s Stats
	const q = `
		SELECT
			COUNT(*) FILTER (WHERE status = 'new'),
			COUNT(*) FILTER (WHERE status = 'triaged' AND priority = 'critical'),
			(SELECT COUNT(*) FROM cases WHERE state <> 'closed'),
			(SELECT COUNT(*) FROM appointments
			   WHERE status = 'scheduled'
			     AND starts_at >= date_trunc('day', $1::timestamptz)
			     AND starts_at <  date_trunc('day', $1::timestamptz) + interval '1 day'),
			COUNT(*) FILTER (WHERE status = 'triaged'
			                   AND triaged_at + make_interval(hours => sla_hours) < $1::timestamptz),
			COALESCE(AVG(EXTRACT(EPOCH FROM (triaged_at - created_at))/60)
			         FILTER (WHERE triaged_at IS NOT NULL
			                   AND triaged_at > $1::timestamptz - interval '7 days'), 0)
		FROM applications`

	var avgTriage float64
	err := r.pool.QueryRow(ctx, q, now).Scan(
		&s.Pending, &s.Critical, &s.OpenCases, &s.TodayAppts, &s.SLAOverdue, &avgTriage,
	)
	s.AvgTriageMin = int(avgTriage)
	if err != nil {
		return Stats{}, fmt.Errorf("panel istatistikleri: %w", err)
	}
	return s, nil
}

// Timeline — son olayları outbox'tan okur.
func (r *Repo) Timeline(ctx context.Context, filter string, limit int) ([]TimelineRow, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}

	const q = `
		SELECT created_at, event_type, aggregate_id, payload
		FROM platform_outbox
		WHERE ($1 = '' OR event_type ILIKE $1 || '%')
		ORDER BY created_at DESC
		LIMIT $2`

	rows, err := r.pool.Query(ctx, q, filter, limit)
	if err != nil {
		return nil, fmt.Errorf("zaman çizelgesi: %w", err)
	}
	defer rows.Close()

	out := make([]TimelineRow, 0, limit)
	for rows.Next() {
		var (
			row     TimelineRow
			payload map[string]string
		)
		if scanErr := rows.Scan(&row.OccurredAt, &row.EventType, &row.Aggregate, &payload); scanErr != nil {
			return nil, scanErr
		}
		row.Payload = payload
		out = append(out, row)
	}
	return out, rows.Err()
}
