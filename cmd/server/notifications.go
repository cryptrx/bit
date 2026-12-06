package main

import (
	"context"
	"log/slog"
	"strings"

	"github.com/cryptrx/bit/internal/platform/notify"
	"github.com/cryptrx/bit/internal/platform/outboxdispatch"
)

// registerNotifications — olayları bildirimlere bağlar.
//
// Kural: olay payload'ında PII olmadığı için bildirim metni olaydan değil,
// sabit şablonlardan üretilir; alıcı bilgisi ilgili depodan çözülür.
func registerNotifications(d *outboxdispatch.Dispatcher, n notify.Notifier) *outboxdispatch.Dispatcher {
	d.On("cases.ApplicationFiled", func(ctx context.Context, _ string, aggregateID string, _ map[string]string) error {
		return n.Send(ctx, notify.Message{
			Channel:  "email",
			To:       "destek@bit.local", // triage kuyruğu adresi (üretimde yapılandırılır)
			Subject:  "Yeni başvuru alındı",
			Body:     "Yeni bir mobbing başvurusu triage kuyruğuna düştü. Başvuru: " + short(aggregateID),
			Template: "application_filed",
		})
	})

	d.On("cases.ApplicationTriaged", func(ctx context.Context, _ string, aggregateID string, payload map[string]string) error {
		priority := payload["priority"]
		channel := "email"
		if priority == "critical" || priority == "high" {
			channel = "sms" // acil vakalar SMS ile de uyarılır
		}
		return n.Send(ctx, notify.Message{
			Channel:  channel,
			To:       "nobetci@bit.local",
			Subject:  "Triyaj tamamlandı: " + priority,
			Body:     "Başvuru " + short(aggregateID) + " öncelik: " + priority + " (SLA " + payload["sla_hours"] + " saat).",
			Template: "application_triaged",
			Meta:     map[string]string{"priority": priority},
		})
	})

	d.On("cases.CaseAssigned", func(ctx context.Context, _ string, aggregateID string, payload map[string]string) error {
		return n.Send(ctx, notify.Message{
			Channel:  "email",
			To:       "uzman@bit.local",
			Subject:  "Yeni vaka atandı",
			Body:     "Vaka " + short(aggregateID) + " size atandı (rol: " + payload["role"] + ").",
			Template: "case_assigned",
		})
	})

	d.On("cases.AppointmentScheduled", func(ctx context.Context, _ string, aggregateID string, payload map[string]string) error {
		return n.Send(ctx, notify.Message{
			Channel:  "email",
			To:       "danisan@bit.local",
			Subject:  "Randevunuz planlandı",
			Body:     "Vaka " + short(aggregateID) + " için randevu: " + payload["starts_at"],
			Template: "appointment_scheduled",
		})
	})

	d.On("evidence.EvidenceSealed", func(ctx context.Context, _ string, aggregateID string, payload map[string]string) error {
		return n.Send(ctx, notify.Message{
			Channel:  "email",
			To:       "delil@bit.local",
			Subject:  "Delil mühürlendi",
			Body:     "Delil " + short(aggregateID) + " mühürlendi. Özet: " + short(payload["digest"]),
			Template: "evidence_sealed",
		})
	})

	d.On("legal.RequestMatched", func(ctx context.Context, _ string, aggregateID string, payload map[string]string) error {
		return n.Send(ctx, notify.Message{
			Channel:  "email",
			To:       "avukat@bit.local",
			Subject:  "Hukuki talep eşleşti",
			Body:     "Talep " + short(aggregateID) + " avukat " + short(payload["lawyer_id"]) + " ile eşleşti.",
			Template: "legal_matched",
		})
	})

	d.On("funding.DonationSucceeded", func(ctx context.Context, _ string, aggregateID string, payload map[string]string) error {
		return n.Send(ctx, notify.Message{
			Channel:  "email",
			To:       "bagis@bit.local",
			Subject:  "Bağışınız için teşekkürler",
			Body:     "Bağış " + short(aggregateID) + " alındı (" + payload["amount"] + " kuruş " + payload["currency"] + "). Makbuzunuzu panelden indirebilirsiniz.",
			Template: "donation_thanks",
		})
	})

	return d
}

// short — kimlik kısaltma (loglarda tam UUID taşımamak için).
func short(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

var _ = strings.TrimSpace
var _ = slog.Info
