package outbox

import (
	"context"
	"fmt"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/google/uuid"
)

func (r *Repository) MarkPublished(ctx context.Context, id uuid.UUID, publishedAt time.Time) error {
	query, args, err := sq.Update("outbox_events").
		Set(publishedAtColumn, publishedAt).
		Set("last_error", nil).
		Where(sq.Eq{
			"id":              id,
			publishedAtColumn: nil,
		}).
		PlaceholderFormat(sq.Dollar).
		ToSql()
	if err != nil {
		return fmt.Errorf("build mark outbox event published query: %w", err)
	}

	if _, err := r.txManager.Executor(ctx).Exec(ctx, query, args...); err != nil {
		return fmt.Errorf("mark outbox event published: %w", err)
	}

	return nil
}

func (r *Repository) MarkFailed(
	ctx context.Context,
	id uuid.UUID,
	nextAttemptAt time.Time,
	reason string,
) error {
	query, args, err := sq.Update("outbox_events").
		Set("attempts", sq.Expr("attempts + 1")).
		Set("next_attempt_at", nextAttemptAt).
		Set("last_error", reason).
		Where(sq.Eq{
			"id":              id,
			publishedAtColumn: nil,
		}).
		PlaceholderFormat(sq.Dollar).
		ToSql()
	if err != nil {
		return fmt.Errorf("build mark outbox event failed query: %w", err)
	}

	if _, err := r.txManager.Executor(ctx).Exec(ctx, query, args...); err != nil {
		return fmt.Errorf("mark outbox event failed: %w", err)
	}

	return nil
}
