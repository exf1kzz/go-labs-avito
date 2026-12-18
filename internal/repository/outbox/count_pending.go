package outbox

import (
	"context"
	"fmt"

	sq "github.com/Masterminds/squirrel"
)

func (r *Repository) CountPending(ctx context.Context) (int64, error) {
	query, args, err := sq.Select("COUNT(*)").
		From("outbox_events").
		Where(sq.Eq{publishedAtColumn: nil}).
		PlaceholderFormat(sq.Dollar).
		ToSql()
	if err != nil {
		return 0, fmt.Errorf("build count pending outbox events query: %w", err)
	}

	var count int64
	err = r.txManager.Executor(ctx).
		QueryRow(ctx, query, args...).
		Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count pending outbox events: %w", err)
	}

	return count, nil
}
