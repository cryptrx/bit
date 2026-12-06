// Package audit — KVKK uyumlu, değişmez (append-only) denetim izi.
//
// Her kayıt bir öncekinin hash'ini içerir: herhangi bir satırın değiştirilmesi
// veya silinmesi zinciri kırar ve Verify ile tespit edilir.
//
// Tasarım:
//
//	hash = sha256(prev_hash || actor || action || entity_type || entity_id || at || metadata)
//
// Zincir global tek sıradır (id monotonik) ki silme tespit edilebilsin.
package audit

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// advisoryKey — audit zinciri için sabit advisory lock anahtarı.
const advisoryKey int64 = 0x62697461 // "bita"

// Entry — denetim kaydı.
type Entry struct {
	ID         int64
	ActorID    string
	Action     string // "create" | "update" | "delete" | "login" | "export" | "verify"
	EntityType string // "case" | "evidence" | "donation" ...
	EntityID   string
	Metadata   map[string]string
	At         time.Time
	PrevHash   string
	Hash       string
}

// Writer — denetim yazıcısı.
type Writer struct {
	pool *pgxpool.Pool
}

// New — yazıcı üretir.
func New(pool *pgxpool.Pool) *Writer { return &Writer{pool: pool} }

// RecordInput — kayıt isteği.
type RecordInput struct {
	ActorID    string
	Action     string
	EntityType string
	EntityID   string
	Metadata   map[string]string
}

// Record — zincire yeni kayıt ekler (atomik).
//
// SELECT ... FOR UPDATE ile son kaydı kilitleyip prev_hash'i okur; yarışsız.
func (w *Writer) Record(ctx context.Context, in RecordInput) (Entry, error) {
	tx, err := w.pool.Begin(ctx)
	if err != nil {
		return Entry{}, fmt.Errorf("audit tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Eşzamanlı yazımları serileştir. Boş tabloda FOR UPDATE satır bulamaz;
	// advisory lock her durumda çalışır (audit düşük hacim, bütünlük kritik).
	if _, lockErr := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, advisoryKey); lockErr != nil {
		return Entry{}, fmt.Errorf("audit lock: %w", lockErr)
	}

	// Son kaydın hash'ini kilitle
	var prevHash string
	err = tx.QueryRow(ctx,
		`SELECT hash FROM audit_log ORDER BY id DESC LIMIT 1 FOR UPDATE`).Scan(&prevHash)
	if err != nil && err.Error() != "no rows in result set" {
		// boş tablo → genesis
		prevHash = ""
	}

	// Postgres timestamptz mikrosaniye hassasiyetinde saklar; hash'i aynı
	// hassasiyetle hesapla ki Verify yeniden üretebilsin.
	now := time.Now().UTC().Truncate(time.Microsecond)
	// nil map → JSONB NULL olur (NOT NULL ihlali); boş map'e çevir.
	meta := in.Metadata
	if meta == nil {
		meta = map[string]string{}
	}
	canonical := canonicalMetadata(meta)
	hash := computeHash(prevHash, in.ActorID, in.Action, in.EntityType, in.EntityID, now, canonical)

	var id int64
	err = tx.QueryRow(ctx, `
		INSERT INTO audit_log (actor_id, action, entity_type, entity_id, metadata, at, prev_hash, hash)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`,
		in.ActorID, in.Action, in.EntityType, in.EntityID, meta, now, prevHash, hash).Scan(&id)
	if err != nil {
		return Entry{}, fmt.Errorf("audit insert: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Entry{}, err
	}

	return Entry{ID: id, ActorID: in.ActorID, Action: in.Action, EntityType: in.EntityType,
		EntityID: in.EntityID, Metadata: meta, At: now, PrevHash: prevHash, Hash: hash}, nil
}

// VerifyResult — zincir doğrulama sonucu.
type VerifyResult struct {
	Total       int   `json:"total"`
	Valid       bool  `json:"valid"`
	BrokenAtID  int64 `json:"broken_at_id,omitempty"`
	MissingRows int   `json:"missing_rows"`
}

// Verify — tüm zinciri baştan sona doğrular.
func (w *Writer) Verify(ctx context.Context) (VerifyResult, error) {
	rows, err := w.pool.Query(ctx, `
		SELECT id, actor_id, action, entity_type, entity_id, metadata, at, prev_hash, hash
		FROM audit_log ORDER BY id ASC`)
	if err != nil {
		return VerifyResult{}, err
	}
	defer rows.Close()

	var (
		count    int
		expected int64 = 1
		prevHash string
		res      = VerifyResult{Valid: true}
	)
	for rows.Next() {
		var e Entry
		if scanErr := rows.Scan(&e.ID, &e.ActorID, &e.Action, &e.EntityType, &e.EntityID,
			&e.Metadata, &e.At, &e.PrevHash, &e.Hash); scanErr != nil {
			return VerifyResult{}, scanErr
		}
		count++

		// id atlaması → silinmiş satır
		if e.ID != expected {
			res.MissingRows += int(e.ID - expected)
		}
		expected = e.ID + 1

		// prev_hash uyuşmalı
		if e.PrevHash != prevHash {
			res.Valid = false
			if res.BrokenAtID == 0 {
				res.BrokenAtID = e.ID
			}
		}
		// kendi hash'i yeniden hesaplanmalı
		want := computeHash(e.PrevHash, e.ActorID, e.Action, e.EntityType, e.EntityID, e.At, canonicalMetadata(e.Metadata))
		if want != e.Hash {
			res.Valid = false
			if res.BrokenAtID == 0 {
				res.BrokenAtID = e.ID
			}
		}
		prevHash = e.Hash
	}
	if err := rows.Err(); err != nil {
		return VerifyResult{}, err
	}
	res.Total = count
	if res.MissingRows > 0 {
		res.Valid = false
	}
	return res, nil
}

// List — son kayıtlar (panel için).
func (w *Writer) List(ctx context.Context, limit int) ([]Entry, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := w.pool.Query(ctx, `
		SELECT id, actor_id, action, entity_type, entity_id, metadata, at, prev_hash, hash
		FROM audit_log ORDER BY id DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Entry
	for rows.Next() {
		var e Entry
		if scanErr := rows.Scan(&e.ID, &e.ActorID, &e.Action, &e.EntityType, &e.EntityID,
			&e.Metadata, &e.At, &e.PrevHash, &e.Hash); scanErr != nil {
			return nil, scanErr
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// computeHash — zincir hash'i.
func computeHash(prevHash, actor, action, entityType, entityID string, at time.Time, canonicalMeta string) string {
	h := sha256.New()
	h.Write([]byte(prevHash))
	h.Write([]byte{0})
	h.Write([]byte(actor))
	h.Write([]byte{0})
	h.Write([]byte(action))
	h.Write([]byte{0})
	h.Write([]byte(entityType))
	h.Write([]byte{0})
	h.Write([]byte(entityID))
	h.Write([]byte{0})
	h.Write([]byte(at.UTC().Truncate(time.Microsecond).Format(time.RFC3339Nano)))
	h.Write([]byte{0})
	h.Write([]byte(canonicalMeta))
	return hex.EncodeToString(h.Sum(nil))
}

// canonicalMetadata — deterministik JSON (anahtarlar sıralı).
func canonicalMetadata(m map[string]string) string {
	if len(m) == 0 {
		return "{}"
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	ordered := make(map[string]string, len(m))
	for _, k := range keys {
		ordered[k] = m[k]
	}
	b, _ := json.Marshal(ordered)
	return string(b)
}
