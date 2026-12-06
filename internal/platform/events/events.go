// Package events — paylaşılan çekirdek (shared kernel).
//
// Yalnızca TİP ve ARAYÜZ içerir: iş mantığı YOK, framework YOK, dış bağımlılık YOK.
// Amaç: bağlamlar birbirini import etmeden ortak olay sözleşmesini paylaşsın.
//
// Kural: bu pakete yalnızca saf Go eklenebilir (stdlib dışında import yasak).
package events

import (
	"context"
	"time"
)

// Event — outbox'a yazılan ve abonelere dağıtılan olay.
// `Type` biçimi: "<bağlam>.<OlayAdı>" — ör. "cases.ApplicationFiled".
type Event struct {
	Type        string
	AggregateID string
	Payload     map[string]string
	OccurredAt  time.Time
}

// New — zaman damgası eklenmiş olay üretir.
func New(eventType, aggregateID string, payload map[string]string) Event {
	return Event{
		Type:        eventType,
		AggregateID: aggregateID,
		Payload:     payload,
		OccurredAt:  time.Now().UTC(),
	}
}

// Publisher — olayları kalıcı kuyruğa yazma portu (uygulama katmanı kullanır).
type Publisher interface {
	Publish(ctx context.Context, evs ...Event) error
}

// Subscriber — olay tüketen taraf (CELERY/Go dispatcher veya test).
type Subscriber interface {
	Handle(ctx context.Context, ev Event) error
}
