// Package application — comms bağlamının use case'leri ve portları.
package application

import (
	"context"
	"time"

	"github.com/cryptrx/bit/internal/contexts/comms/domain"
	"github.com/cryptrx/bit/internal/platform/events"
)

// Portlar.

// ThreadRepository — görüşme saklama.
type ThreadRepository interface {
	CreateThread(ctx context.Context, t domain.Thread) (string, error)
	GetThread(ctx context.Context, id string) (domain.Thread, error)
	UpdateThread(ctx context.Context, t domain.Thread) error
	ListThreadsFor(ctx context.Context, userID string, limit int) ([]domain.Thread, error)
}

// MessageRepository — mesaj saklama (yalnız ekleme + okundu işareti).
type MessageRepository interface {
	Add(ctx context.Context, m domain.Message) (string, error)
	List(ctx context.Context, threadID string, limit int) ([]domain.Message, error)
	MarkRead(ctx context.Context, messageID string, at time.Time) error
}

// Clock — test edilebilir saat.
type Clock interface{ Now() time.Time }

// EventPublisher — outbox portu.
type EventPublisher = events.Publisher

// Tx — transaction içi depolar.
type Tx interface {
	Threads() ThreadRepository
	Messages() MessageRepository
	Events() EventPublisher
}

// UnitOfWork — transaction sınırı.
type UnitOfWork interface {
	Do(ctx context.Context, fn func(ctx context.Context, tx Tx) error) error
}

// systemClock — gerçek saat.
type systemClock struct{}

func (systemClock) Now() time.Time { return time.Now().UTC() }

// NewClock — varsayılan saat.
func NewClock() Clock { return systemClock{} }

// --- DTO'lar ---

// ThreadDTO — görüşme görünümü.
type ThreadDTO struct {
	ID           string            `json:"id"`
	CaseID       string            `json:"case_id"`
	Kind         string            `json:"kind"`
	State        string            `json:"state"`
	Participants map[string]string `json:"participants"`
	OpenedAt     time.Time         `json:"opened_at"`
}

// MessageDTO — mesaj görünümü.
type MessageDTO struct {
	ID       string     `json:"id"`
	SenderID string     `json:"sender_id"`
	Body     string     `json:"body"`
	SentAt   time.Time  `json:"sent_at"`
	ReadAt   *time.Time `json:"read_at,omitempty"`
}

func toThreadDTO(t domain.Thread) ThreadDTO {
	return ThreadDTO{ID: t.ID, CaseID: t.CaseID, Kind: string(t.Kind), State: string(t.State),
		Participants: t.Participants, OpenedAt: t.OpenedAt}
}

func toMessageDTO(m domain.Message) MessageDTO {
	return MessageDTO{ID: m.ID, SenderID: m.SenderID, Body: m.Body, SentAt: m.SentAt, ReadAt: m.ReadAt}
}

// --- Use case: OpenThread ---

// OpenInput — görüşme açma isteği.
type OpenInput struct {
	CaseID       string
	Kind         string
	Participants map[string]string
}

// OpenThread — yeni görüşme.
type OpenThread struct {
	uow   UnitOfWork
	clock Clock
}

// NewOpenThread — enjeksiyon.
func NewOpenThread(uow UnitOfWork, clock Clock) *OpenThread {
	return &OpenThread{uow: uow, clock: clock}
}

// Execute — görüşme açar.
func (uc *OpenThread) Execute(ctx context.Context, in OpenInput) (ThreadDTO, error) {
	kind, err := domain.ParseKind(in.Kind)
	if err != nil {
		return ThreadDTO{}, err
	}
	th, err := domain.OpenThread(in.CaseID, kind, in.Participants, uc.clock.Now())
	if err != nil {
		return ThreadDTO{}, err
	}
	err = uc.uow.Do(ctx, func(ctx context.Context, tx Tx) error {
		id, createErr := tx.Threads().CreateThread(ctx, th)
		if createErr != nil {
			return createErr
		}
		th.ID = id
		return tx.Events().Publish(ctx, domain.ThreadOpened(th))
	})
	if err != nil {
		return ThreadDTO{}, err
	}
	return toThreadDTO(th), nil
}

// --- Use case: SendMessage ---

// SendInput — mesaj gönderme isteği.
type SendInput struct {
	ThreadID string
	SenderID string
	Body     string
}

// SendMessage — mesaj gönderir.
type SendMessage struct {
	uow   UnitOfWork
	clock Clock
}

// NewSendMessage — enjeksiyon.
func NewSendMessage(uow UnitOfWork, clock Clock) *SendMessage {
	return &SendMessage{uow: uow, clock: clock}
}

// Execute — kuralları denetler, kaydeder, olay yayınlar.
func (uc *SendMessage) Execute(ctx context.Context, in SendInput) (MessageDTO, error) {
	var out domain.Message

	err := uc.uow.Do(ctx, func(ctx context.Context, tx Tx) error {
		th, getErr := tx.Threads().GetThread(ctx, in.ThreadID)
		if getErr != nil {
			return getErr
		}
		msg, msgErr := domain.NewMessage(th, in.SenderID, in.Body, uc.clock.Now())
		if msgErr != nil {
			return msgErr
		}
		id, addErr := tx.Messages().Add(ctx, msg)
		if addErr != nil {
			return addErr
		}
		msg.ID = id
		out = msg
		return tx.Events().Publish(ctx, domain.MessageSent(msg))
	})
	if err != nil {
		return MessageDTO{}, err
	}
	return toMessageDTO(out), nil
}

// --- Use case: ListMessages ---

// ListMessages — görüşme mesajlarını okur (yalnız taraf).
type ListMessages struct {
	uow UnitOfWork
}

// NewListMessages — enjeksiyon.
func NewListMessages(uow UnitOfWork) *ListMessages { return &ListMessages{uow: uow} }

// Execute — taraf denetimi + liste.
func (uc *ListMessages) Execute(ctx context.Context, threadID, userID string, limit int) ([]MessageDTO, error) {
	var out []MessageDTO
	err := uc.uow.Do(ctx, func(ctx context.Context, tx Tx) error {
		th, getErr := tx.Threads().GetThread(ctx, threadID)
		if getErr != nil {
			return getErr
		}
		if !th.IsParticipant(userID) {
			return domain.ErrNotParticipant
		}
		msgs, listErr := tx.Messages().List(ctx, threadID, limit)
		if listErr != nil {
			return listErr
		}
		out = make([]MessageDTO, 0, len(msgs))
		for _, m := range msgs {
			out = append(out, toMessageDTO(m))
		}
		return nil
	})
	return out, err
}

// --- Use case: CloseThread ---

// CloseThread — görüşmeyi kapatır.
type CloseThread struct {
	uow   UnitOfWork
	clock Clock
}

// NewCloseThread — enjeksiyon.
func NewCloseThread(uow UnitOfWork, clock Clock) *CloseThread {
	return &CloseThread{uow: uow, clock: clock}
}

// Execute — kapatır.
func (uc *CloseThread) Execute(ctx context.Context, threadID, userID string) (ThreadDTO, error) {
	var out domain.Thread
	err := uc.uow.Do(ctx, func(ctx context.Context, tx Tx) error {
		th, getErr := tx.Threads().GetThread(ctx, threadID)
		if getErr != nil {
			return getErr
		}
		if !th.IsParticipant(userID) {
			return domain.ErrNotParticipant
		}
		if closeErr := th.Close(uc.clock.Now()); closeErr != nil {
			return closeErr
		}
		if updateErr := tx.Threads().UpdateThread(ctx, th); updateErr != nil {
			return updateErr
		}
		out = th
		return nil
	})
	if err != nil {
		return ThreadDTO{}, err
	}
	return toThreadDTO(out), nil
}
