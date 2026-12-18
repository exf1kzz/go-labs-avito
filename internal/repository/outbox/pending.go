package outbox

import (
	"context"
	"fmt"
	"time"

	sq "github.com/Masterminds/squirrel"

	"github.com/exf1kzz/go-labs-avito/internal/model"
)

func (r *Repository) FetchPending(ctx context.Context, now time.Time, limit int) ([]model.OutboxEvent, error) {
	if limit <= 0 {
		return nil, fmt.Errorf("outbox batch size must be positive")
	}

	previous := sq.Select("1").
		From("outbox_events AS previous").
		Where(sq.Eq{"previous.published_at": nil}).
		Where("previous.aggregate_type = e.aggregate_type").
		Where("previous.aggregate_id = e.aggregate_id").
		Where("(previous.created_at, previous.id) < (e.created_at, e.id)")

	query, args, err := sq.Select(
		"e.id",
		"e.aggregate_type",
		"e.aggregate_id",
		"e.event_type",
		"e.payload",
		"e.created_at",
		"e.attempts",
	).
		From("outbox_events AS e").
		Where(sq.Eq{"e.published_at": nil}).
		Where(sq.LtOrEq{"e.next_attempt_at": now}).
		Where(sq.Expr("NOT EXISTS (?)", previous)).
		OrderBy("e.next_attempt_at", "e.created_at", "e.id").
		Limit(uint64(limit)).
		Suffix("FOR UPDATE OF e SKIP LOCKED").
		PlaceholderFormat(sq.Dollar).
		ToSql()
	if err != nil {
		return nil, fmt.Errorf("build pending outbox events query: %w", err)
	}

	rows, err := r.txManager.Executor(ctx).Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("fetch pending outbox events: %w", err)
	}
	defer rows.Close()

	events := make([]model.OutboxEvent, 0, limit)

	for rows.Next() {
		var event model.OutboxEvent

		if err := rows.Scan(
			&event.ID,
			&event.AggregateType,
			&event.AggregateID,
			&event.EventType,
			&event.Payload,
			&event.CreatedAt,
			&event.Attempts,
		); err != nil {
			return nil, fmt.Errorf("scan outbox event: %w", err)
		}

		events = append(events, event)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate outbox events: %w", err)
	}

	return events, nil
}
