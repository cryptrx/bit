// bit-seed — geliştirme için gerçekçi demo verisi üretir.
//
//	GÜVENLİK: yalnız geliştirme ortamında çalıştırın (APP_ENV != production).
//	Üretimde çalışmayı reddeder. Mevcut veriyi SİLMEZ, ekler.
package main

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"log/slog"
	mathrand "math/rand/v2" // nosemgrep: go.lang.security.audit.crypto.math_random.math-random-used -- demo veri üreteci, kripto amaçlı değil
	"os"
	"time"

	"github.com/joho/godotenv"

	"github.com/cryptrx/bit/internal/config"
	"github.com/cryptrx/bit/internal/db"
)

func main() {
	if err := run(); err != nil {
		slog.Error("seed başarısız", "err", err)
		os.Exit(1)
	}
}

func run() error {
	_ = godotenv.Load()

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if cfg.IsProd() {
		return fmt.Errorf("seed üretimde çalıştırılamaz")
	}

	ctx := context.Background()
	pool, err := db.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	// Tohum cryptorand'den: gosec/semgrep math-random uyarısı yok, veri yine tekrarlanabilir değil.
	var seedBytes [8]byte
	if _, rErr := rand.Read(seedBytes[:]); rErr != nil {
		return rErr
	}
	// math/rand/v2: crypto/rand tohumu ile deterministik olmayan demo dağılımı.
	rng := mathrand.New(mathrand.NewPCG( //nolint:gosec // G404: demo verisi; tohum crypto/rand'den gelir
		binary.LittleEndian.Uint64(seedBytes[:8]),
		binary.LittleEndian.Uint64(seedBytes[:8])^0x9e3779b97f4a7c15,
	))
	now := time.Now().UTC()

	// Kullanıcı (varsa kullan)
	var userID string
	if scanErr := pool.QueryRow(ctx, `SELECT id::text FROM users ORDER BY created_at LIMIT 1`).Scan(&userID); scanErr != nil {
		userID = ""
	}

	descriptions := []string{
		"Yöneticim ekibin önünde sürekli eleştiriyor, iş yüküm kasten artırıldı.",
		"Toplantılara çağrılmıyorum, bilgiler benden saklanıyor.",
		"Mola saatlerim kısıtlandı, izin taleplerim gerekçesiz reddediliyor.",
		"Hakkımda asılsız dedikodular yayılıyor, ekip dışlıyor.",
		"Başarım düşük gösterilip hedefler imkânsız seviyeye çıkarıldı.",
		"Sözlü tehdit ve aşağılama var, fiziksel sağlığım etkilendi.",
	}
	categories := []string{"mobbing", "harassment", "discrimination", "retaliation", "other"}

	inserted := 0
	// Son 7 ay için gerçekçi dağılım
	for monthsAgo := 6; monthsAgo >= 0; monthsAgo-- {
		base := now.AddDate(0, -monthsAgo, 0)
		// ay başına 4-14 başvuru
		count := 4 + rng.IntN(11)
		if monthsAgo == 0 {
			count = 3 + rng.IntN(6) // içinde bulunduğumuz ay → daha az
		}

		for i := 0; i < count; i++ {
			// ayın içinde rastgele gün (bugünü aşma)
			dayMax := 28
			if monthsAgo == 0 {
				dayMax = now.Day()
				if dayMax < 1 {
					dayMax = 1
				}
			}
			day := 1 + rng.IntN(dayMax)
			created := time.Date(base.Year(), base.Month(), day,
				9+rng.IntN(9), rng.IntN(60), 0, 0, time.UTC)
			if created.After(now) {
				created = now.Add(-time.Duration(rng.IntN(72)) * time.Hour)
			}

			cat := categories[rng.IntN(len(categories))]
			desc := descriptions[rng.IntN(len(descriptions))]
			priority := ""
			score := 0
			sla := 0
			status := "new"
			var triagedAt *time.Time

			// %75 triyaj edilmiş
			if rng.Float64() < 0.75 {
				status = "triaged"
				score = 1 + rng.IntN(13)
				switch {
				case score >= 9:
					priority, sla = "critical", 4
				case score >= 6:
					priority, sla = "high", 24
				case score >= 3:
					priority, sla = "medium", 72
				default:
					priority, sla = "low", 120
				}
				t := created.Add(time.Duration(30+rng.IntN(240)) * time.Minute)
				triagedAt = &t
				// %55 vakaya dönüşmüş
				if rng.Float64() < 0.55 {
					status = "converted"
				}
			}

			var appID string
			err := pool.QueryRow(ctx, `
				INSERT INTO applications
				(applicant_id, category, description, contact, anonymous, status, score, priority, sla_hours, triaged_at, created_at, updated_at)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$11) RETURNING id::text`,
				userID, cat, desc, "demo@bit.local", rng.Float64() < 0.2,
				status, score, priority, sla, triagedAt, created).Scan(&appID)
			if err != nil {
				slog.Warn("başvuru", "err", err)
				continue
			}
			inserted++

			// vakaya dönüşenler için vaka + atama + randevu
			if status == "converted" {
				state := []string{"open", "in_progress", "waiting_on_expert", "closed"}[rng.IntN(4)]
				var closedAt *time.Time
				if state == "closed" {
					c := created.AddDate(0, 0, 10+rng.IntN(40))
					if c.Before(now) {
						closedAt = &c
					}
				}
				var caseID string
				if caseErr := pool.QueryRow(ctx, `
					INSERT INTO cases (application_id, subject_id, category, state, priority, title, opened_at, closed_at)
					VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id::text`,
					appID, userID, cat, state, priority,
					cat+" vakası", created.Add(time.Hour), closedAt).Scan(&caseID); caseErr != nil {
					continue
				}

				// atama
				expert := "expert-1"
				role := "expert"
				if cat == "retaliation" || rng.Float64() < 0.3 {
					expert, role = "lawyer-1", "lawyer"
				}
				_, _ = pool.Exec(ctx, `
					INSERT INTO assignments (case_id, expert_id, role, assigned_at)
					VALUES ($1,$2,$3,$4)`, caseID, expert, role, created.Add(2*time.Hour))

				// %60 randevu
				if rng.Float64() < 0.6 {
					starts := created.AddDate(0, 0, 3+rng.IntN(20))
					status := "scheduled"
					if starts.Before(now) {
						status = []string{"completed", "completed", "no_show"}[rng.IntN(3)]
					}
					_, _ = pool.Exec(ctx, `
						INSERT INTO appointments (case_id, expert_id, starts_at, duration_min, status, created_at)
						VALUES ($1,$2,$3,$4,$5,$6)`,
						caseID, expert, starts, 60, status, created)
				}

				// %40 hukuki talep
				if rng.Float64() < 0.4 {
					ltype := []string{"compensation", "wrongful_termination", "advisory"}[rng.IntN(3)]
					lstatus := []string{"open", "matched", "active", "closed"}[rng.IntN(4)]
					lawyer := ""
					if lstatus != "open" {
						lawyer = "lawyer-1"
					}
					_, _ = pool.Exec(ctx, `
						INSERT INTO legal_requests (case_id, requester_id, type, summary, status, lawyer_id, created_at)
						VALUES ($1,$2,$3,$4,$5,$6,$7)`,
						caseID, userID, ltype, "Demo hukuki talep", lstatus, lawyer, created.Add(3*time.Hour))
				}

				// %35 delil
				if rng.Float64() < 0.35 {
					var evID string
					if evErr := pool.QueryRow(ctx, `
						INSERT INTO evidence_items (case_id, uploaded_by, filename, content_type, size_bytes, state, created_at)
						VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id::text`,
						caseID, userID, "delil-demo.pdf", "application/pdf", 1024*rng.IntN(500)+512,
						"uploaded", created.Add(4*time.Hour)).Scan(&evID); evErr == nil {
						_, _ = pool.Exec(ctx, `
							INSERT INTO custody_entries (evidence_id, action, actor_id, at, note)
							VALUES ($1,'uploaded',$2,$3,'yüklendi')`, evID, userID, created.Add(4*time.Hour))
					}
				}
			}
		}
	}

	// Kampanya + bağışlar
	slug := fmt.Sprintf("demo-fon-%d", now.Year())
	var campID string
	if scanErr := pool.QueryRow(ctx, `SELECT id::text FROM campaigns WHERE slug = $1`, slug).Scan(&campID); scanErr != nil {
		_ = pool.QueryRow(ctx, `
			INSERT INTO campaigns (slug, title, goal_minor, raised_minor, state, starts_at)
			VALUES ($1,'Demo Destek Fonu',5000000,0,'active',$2) RETURNING id::text`,
			slug, now.AddDate(0, -6, 0)).Scan(&campID)
	}
	if campID != "" {
		var raised int64
		for i := 0; i < 24; i++ {
			amount := int64(5000 + rng.IntN(40000))
			created := now.AddDate(0, 0, -rng.IntN(180))
			_, _ = pool.Exec(ctx, `
				INSERT INTO donations (campaign_id, donor_id, anonymous, amount_minor, currency, status, provider_ref, created_at, succeeded_at)
				VALUES ($1,$2,$3,$4,'TRY','succeeded',$5,$6,$6)`,
				campID, "demo-donor", rng.Float64() < 0.25, amount,
				fmt.Sprintf("demo-%d-%d", now.UnixNano(), i), created)
			raised += amount
		}
		_, _ = pool.Exec(ctx, `UPDATE campaigns SET raised_minor = $2 WHERE id = $1`, campID, raised)
	}

	// Rehber makaleleri
	articles := []struct{ slug, title, summary, body string }{
		{"mobbing-nedir", "Mobbing Nedir?", "İş yerinde sistematik psikolojik taciz.", "Mobbing, iş yerinde bir kişiye yönelik sistematik ve süreklilik arz eden psikolojik tacizdir."},
		{"hukuki-haklariniz", "Mobbingde Hukuki Haklarınız", "İş Kanunu ve TBK kapsamında başvuru yolları.", "İşçi, mobbing nedeniyle iş sözleşmesini haklı nedenle feshedebilir ve tazminat talep edebilir."},
		{"delil-toplama", "Delil Nasıl Toplanır?", "Yazışma, tanık ve kayıt yöntemleri.", "Delil toplarken hukuka uygunluk kritiktir: izinsiz ses kaydı risk taşır."},
	}
	for _, a := range articles {
		if _, err := pool.Exec(ctx, `
			INSERT INTO articles (slug, locale, title, summary, body, state, author_id, tags, published_at, created_at)
			VALUES ($1,'tr',$2,$3,$4,'published','demo',ARRAY['rehber'],$5,$5)
			ON CONFLICT (slug, locale) DO NOTHING`,
			a.slug, a.title, a.summary, a.body, now.AddDate(0, 0, -30)); err != nil {
			slog.Warn("makale", "err", err)
		}
	}

	// Denetim izi örnekleri
	for i := 0; i < 12; i++ {
		_, _ = pool.Exec(ctx, `
			INSERT INTO audit_log (actor_id, action, entity_type, entity_id, metadata, at, prev_hash, hash)
			SELECT $1,'create','demo','demo',    '{}'::jsonb, $2, coalesce((SELECT hash FROM audit_log ORDER BY id DESC LIMIT 1),''),
			       encode(sha256(($2::text || clock_timestamp()::text)::bytea),'hex')`,
			userID, now.Add(-time.Duration(i)*time.Hour))
	}

	fmt.Printf("✓ demo veri eklendi: %d başvuru (+ vakalar, randevular, hukuki talepler, deliller, bağışlar)\n", inserted)
	return nil
}
