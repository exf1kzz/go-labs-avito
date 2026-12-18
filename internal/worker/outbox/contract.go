package outbox

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/exf1kzz/go-labs-avito/internal/model"
)

//go:generate go tool mockgen -source=contract.go -destination=mocks_test.go -package=outbox_test
type eventRepository interface {
	FetchPending(context.Context, time.Time, int) ([]model.OutboxEvent, error)
	MarkPublished(context.Context, uuid.UUID, time.Time) error
	MarkFailed(context.Context, uuid.UUID, time.Time, string) error
}

type eventPublisher interface {
	Publish(context.Context, model.OutboxEvent) error
}

type transactionManager interface {
	Do(context.Context, func(context.Context) error) error
}
