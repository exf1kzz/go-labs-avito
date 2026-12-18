package outbox

import (
	"context"
	"fmt"

	sq "github.com/Masterminds/squirrel"

	"github.com/exf1kzz/go-labs-avito/internal/model"
)

const publishedAtColumn = "published_at"

type Repository struct {
	txManager transactionManager
}

func New(txManager transactionManager) *Repository {
	return &Repository{txManager: txManager}
}

func (r *Repository) Save(ctx context.Context, event model.OutboxEvent) error {
	query, args, err := sq.Insert("outbox_events").
		Columns(
			"id",
			"aggregate_type",
			"aggregate_id",
			"event_type",
			"payload",
			"created_at",
			"next_attempt_at",
		).
		Values(
			event.ID,
			event.AggregateType,
			event.AggregateID,
			event.EventType,
			event.Payload,
			event.CreatedAt,
			event.CreatedAt,
		).
		PlaceholderFormat(sq.Dollar).
		ToSql()
	if err != nil {
		return fmt.Errorf("build insert outbox event query: %w", err)
	}

	if _, err := r.txManager.Executor(ctx).Exec(ctx, query, args...); err != nil {
		return fmt.Errorf("save outbox event: %w", err)
	}

	return nil
}
