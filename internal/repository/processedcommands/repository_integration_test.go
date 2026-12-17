//go:build integration

package processedcommands_test

import (
	"context"
	"os"
	"testing"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domaintrip "github.com/exf1kzz/go-labs-avito/internal/domain/trip"
	"github.com/exf1kzz/go-labs-avito/internal/infra/postgres/transaction"
	"github.com/exf1kzz/go-labs-avito/internal/model"
	"github.com/exf1kzz/go-labs-avito/internal/repository/processedcommands"
	triprepo "github.com/exf1kzz/go-labs-avito/internal/repository/trip"
	createuc "github.com/exf1kzz/go-labs-avito/internal/usecase/trip/create"
	"github.com/exf1kzz/go-labs-avito/internal/usecase/trip/createcommand"
)

func TestCreateCommandIntegration(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	require.NotEmpty(t, dsn, "DATABASE_URL is required")

	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	manager := transaction.NewTransactionManager(pool)
	trips := triprepo.NewTripRepository(manager)
	commands := processedcommands.New(manager)
	uc := createcommand.New(createuc.New(trips, manager), commands, manager)

	driverID := uuid.New()
	rollbackDriverID := uuid.New()

	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()

		query, args, err := sq.Delete("trips").
			Where(sq.Eq{"driver_id": []uuid.UUID{driverID, rollbackDriverID}}).
			PlaceholderFormat(sq.Dollar).
			ToSql()
		if !assert.NoError(t, err) {
			return
		}

		_, err = pool.Exec(cleanupCtx, query, args...)
		assert.NoError(t, err)
	})

	input := model.CreateTripInput{
		UserID:     uuid.New(),
		DriverID:   driverID,
		StartPoint: domaintrip.Point{Latitude: 55.75, Longitude: 37.61},
		EndPoint:   domaintrip.Point{Latitude: 55.76, Longitude: 37.62},
		Price:      100,
	}
	commandID := uuid.New()

	created, err := uc.Execute(ctx, commandID, input)
	require.NoError(t, err)
	require.False(t, created.Duplicate)

	stored, err := trips.GetByID(ctx, created.Trip.ID)
	require.NoError(t, err)
	assert.Equal(t, driverID, stored.DriverID)

	query, args, err := sq.Select("trip_id").
		From("processed_commands").
		Where(sq.Eq{"command_id": commandID}).
		PlaceholderFormat(sq.Dollar).
		ToSql()
	require.NoError(t, err)

	var savedTripID uuid.UUID
	require.NoError(t, pool.QueryRow(ctx, query, args...).Scan(&savedTripID))
	assert.Equal(t, created.Trip.ID, savedTripID)

	duplicate, err := uc.Execute(ctx, commandID, input)
	require.NoError(t, err)
	assert.True(t, duplicate.Duplicate)

	busyCommandID := uuid.New()
	_, err = uc.Execute(ctx, busyCommandID, input)
	require.ErrorIs(t, err, domaintrip.ErrDriverBusy)

	rollbackCommandID := uuid.New()
	input.DriverID = rollbackDriverID
	var rolledBack createcommand.Result

	err = manager.Do(ctx, func(txCtx context.Context) error {
		result, err := uc.Execute(txCtx, rollbackCommandID, input)
		if err != nil {
			return err
		}

		rolledBack = result
		return assert.AnError
	})
	require.ErrorIs(t, err, assert.AnError)
	require.NotEqual(t, uuid.Nil, rolledBack.Trip.ID)

	_, err = trips.GetByID(ctx, rolledBack.Trip.ID)
	require.ErrorIs(t, err, domaintrip.ErrTripNotFound)

	for _, id := range []uuid.UUID{busyCommandID, rollbackCommandID} {
		var processed bool
		err := manager.Do(ctx, func(txCtx context.Context) error {
			var checkErr error
			processed, checkErr = commands.LockAndCheck(txCtx, id)
			return checkErr
		})

		require.NoError(t, err)
		assert.False(t, processed)
	}
}
