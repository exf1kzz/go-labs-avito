package trip

import (
	"context"
	"fmt"

	sq "github.com/Masterminds/squirrel"

	domaintrip "github.com/exf1kzz/go-labs-avito/internal/domain/trip"
)

func (r *TripRepository) CountActive(ctx context.Context) (int64, error) {
	query, args, err := sq.
		Select("COUNT(*)").
		From("trips").
		Where(sq.Eq{statusColumn: domaintrip.ActiveStatus}).
		PlaceholderFormat(sq.Dollar).
		ToSql()
	if err != nil {
		return 0, fmt.Errorf("build count active trips query: %w", err)
	}

	var count int64
	err = r.transactionManager.Executor(ctx).
		QueryRow(ctx, query, args...).
		Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count active trips: %w", err)
	}

	return count, nil
}
