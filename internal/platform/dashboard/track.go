// Package dashboard — zaman çizelgesi verisi (yatay ay şeritleri).
package dashboard

import (
	"context"
	"fmt"
	"math"
	"time"
)

// DayReading — bir günün okuması (grafik noktası).
type DayReading struct {
	Label string
	Value float64
}

// ReadingSeries — grafik kartı serisi.
type ReadingSeries struct {
	Title    string
	Unit     string
	Days     []DayReading
	Average  float64
	Delta    float64
	BandLow  float64
	BandHigh float64
}

// TimelineEvent — sol kolondaki olay hapı.
type TimelineEvent struct {
	Kind  string // appointment | case | legal | evidence | message
	Label string
	Count string
	Tone  string
}

// TimelineMonth — bir ay bloğu.
type TimelineMonth struct {
	Key      string
	Label    string // "Oca"
	Weeks    string // "Hafta 1–2"
	Tone     string
	Count    int
	Events   []TimelineEvent
	Readings []ReadingSeries
}

// MonthTrack — tüm çizelge.
type MonthTrack struct {
	Months []TimelineMonth
	Total  int
}

var monthShort = [...]string{"Oca", "Şub", "Mar", "Nis", "May", "Haz", "Tem", "Ağu", "Eyl", "Eki", "Kas", "Ara"}

// Track — son n aylık zaman çizelgesi (başvuru hacmi + SLA).
func (r *Repo) Track(ctx context.Context, now time.Time, months int) (MonthTrack, error) {
	if months <= 0 || months > 12 {
		months = 6
	}
	start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -(months - 1), 0)

	// BAŞVURU: gün bazında sayı
	appRows, err := r.pool.Query(ctx, `
		SELECT date_trunc('day', created_at)::date AS d, count(*)::int
		FROM applications WHERE created_at >= $1
		GROUP BY d ORDER BY d`, start)
	if err != nil {
		return MonthTrack{}, fmt.Errorf("çizelge başvuru: %w", err)
	}
	defer appRows.Close()
	appByDay := map[string]int{}
	for appRows.Next() {
		var d time.Time
		var c int
		if scanErr := appRows.Scan(&d, &c); scanErr != nil {
			return MonthTrack{}, scanErr
		}
		appByDay[d.Format("2006-01-02")] = c
	}
	if err := appRows.Err(); err != nil {
		return MonthTrack{}, err
	}

	// VAKA / RANDEVU / DELİL / HUKUK: ay bazında sayı
	counts := func(query string) (map[string]int, error) {
		rows, qErr := r.pool.Query(ctx, query, start)
		if qErr != nil {
			return nil, qErr
		}
		defer rows.Close()
		out := map[string]int{}
		for rows.Next() {
			var m time.Time
			var c int
			if scanErr := rows.Scan(&m, &c); scanErr != nil {
				return nil, scanErr
			}
			out[m.Format("2006-01")] = c
		}
		return out, rows.Err()
	}

	caseCounts, cErr := counts(`SELECT date_trunc('month', opened_at), count(*)::int FROM cases WHERE opened_at >= $1 GROUP BY 1`)
	if cErr != nil {
		return MonthTrack{}, cErr
	}
	apptCounts, aErr := counts(`SELECT date_trunc('month', starts_at), count(*)::int FROM appointments WHERE starts_at >= $1 GROUP BY 1`)
	if aErr != nil {
		return MonthTrack{}, aErr
	}
	evCounts, eErr := counts(`SELECT date_trunc('month', created_at), count(*)::int FROM evidence_items WHERE created_at >= $1 GROUP BY 1`)
	if eErr != nil {
		return MonthTrack{}, eErr
	}
	legalCounts, lErr := counts(`SELECT date_trunc('month', created_at), count(*)::int FROM legal_requests WHERE created_at >= $1 GROUP BY 1`)
	if lErr != nil {
		return MonthTrack{}, lErr
	}

	var track MonthTrack
	for i := 0; i < months; i++ {
		m := start.AddDate(0, i, 0)
		key := m.Format("2006-01")

		// Ayı 7 haftalık kovaya böl (gün 1-4, 5-8, ... 29-31).
		// Gelecekteki günleri sayma (seyrelme olmasın).
		buckets := make([]float64, 7)
		lastDay := 31
		if i == months-1 {
			// içinde bulunduğumuz ay → bugüne kadar
			lastDay = now.Day()
		}
		for d := 1; d <= lastDay; d++ {
			day := time.Date(m.Year(), m.Month(), d, 0, 0, 0, 0, time.UTC)
			if day.Month() != m.Month() {
				break
			}
			bi := (d - 1) / 5 // 0..6 (5 günlük kovalar)
			if bi > 6 {
				bi = 6
			}
			buckets[bi] += float64(appByDay[day.Format("2006-01-02")])
		}

		days := make([]DayReading, 7)
		var total float64
		for b := 0; b < 7; b++ {
			days[b] = DayReading{Label: "H" + itoaInt(b+1), Value: buckets[b]}
			total += buckets[b]
		}

		monthTotal := int(math.Round(total))
		avg := 0.0
		if total > 0 {
			avg = total / 7
		}

		// hedef bant: haftada 1..6 başvuru
		const bandLow, bandHigh = 1.0, 6.0

		var delta float64
		if i > 0 && len(track.Months) > 0 {
			prev := track.Months[len(track.Months)-1]
			if len(prev.Readings) > 0 {
				delta = avg - prev.Readings[0].Average
			}
		}

		events := make([]TimelineEvent, 0, 4)
		if c := caseCounts[key]; c > 0 {
			events = append(events, TimelineEvent{Kind: "case", Label: "Vaka", Count: itoaInt(c), Tone: "good"})
		}
		if c := apptCounts[key]; c > 0 {
			events = append(events, TimelineEvent{Kind: "appointment", Label: "Randevu", Count: itoaInt(c), Tone: "info"})
		}
		if c := legalCounts[key]; c > 0 {
			events = append(events, TimelineEvent{Kind: "legal", Label: "Hukuki", Count: itoaInt(c), Tone: "warn"})
		}
		if c := evCounts[key]; c > 0 {
			events = append(events, TimelineEvent{Kind: "evidence", Label: "Delil", Count: itoaInt(c), Tone: "muted"})
		}

		tone := "good"
		if monthTotal > 24 {
			tone = "bad"
		} else if monthTotal > 16 {
			tone = "warn"
		}

		track.Months = append(track.Months, TimelineMonth{
			Key:    key,
			Label:  monthShort[int(m.Month())-1],
			Weeks:  "Hafta 1–2",
			Tone:   tone,
			Count:  monthTotal,
			Events: events,
			Readings: []ReadingSeries{{
				Title:    "Başvuru / hafta",
				Days:     days,
				Average:  math.Round(avg*10) / 10,
				Delta:    math.Round(delta*10) / 10,
				BandLow:  bandLow,
				BandHigh: bandHigh,
			}},
		})
		track.Total += monthTotal
	}
	return track, nil
}

func itoaInt(n int) string {
	if n == 0 {
		return "0"
	}
	var b [12]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
