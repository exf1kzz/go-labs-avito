package processedcommands

import (
	"context"
	"fmt"

	sq "github.com/Masterminds/squirrel"
	"github.com/google/uuid"
)

type Repository struct {
	txManager transactionManager
}

func New(txManager transactionManager) *Repository {
	return &Repository{txManager: txManager}
}

func (r *Repository) LockAndCheck(ctx context.Context, commandID uuid.UUID) (bool, error) {
	query, args, err := sq.Select().
		Column(
			"pg_advisory_xact_lock(hashtextextended(?, 0))",
			commandID.String(),
		).
		PlaceholderFormat(sq.Dollar).
		ToSql()
	if err != nil {
		return false, fmt.Errorf("build command lock query: %w", err)
	}

	executor := r.txManager.Executor(ctx)

	if _, err := executor.Exec(ctx, query, args...); err != nil {
		return false, fmt.Errorf("lock command: %w", err)
	}

	exists := sq.Select("1").
		From("processed_commands").
		Where(sq.Eq{"command_id": commandID})

	query, args, err = sq.Select().
		Column(sq.Expr("EXISTS (?)", exists)).
		PlaceholderFormat(sq.Dollar).
		ToSql()
	if err != nil {
		return false, fmt.Errorf("build processed command query: %w", err)
	}

	var processed bool
	if err := executor.QueryRow(ctx, query, args...).Scan(&processed); err != nil {
		return false, fmt.Errorf("check processed command: %w", err)
	}

	return processed, nil
}

func (r *Repository) Save(ctx context.Context, commandID, tripID uuid.UUID) error {
	query, args, err := sq.Insert("processed_commands").
		Columns("command_id", "trip_id").
		Values(commandID, tripID).
		PlaceholderFormat(sq.Dollar).
		ToSql()
	if err != nil {
		return fmt.Errorf("build insert processed command query: %w", err)
	}

	if _, err := r.txManager.Executor(ctx).Exec(ctx, query, args...); err != nil {
		return fmt.Errorf("save processed command: %w", err)
	}

	return nil
}
