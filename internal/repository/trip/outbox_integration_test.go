//go:build integration

package trip_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domaintrip "github.com/exf1kzz/go-labs-avito/internal/domain/trip"
	"github.com/exf1kzz/go-labs-avito/internal/gateway/tripevents"
	"github.com/exf1kzz/go-labs-avito/internal/infra/postgres/transaction"
	outboxrepo "github.com/exf1kzz/go-labs-avito/internal/repository/outbox"
	finishuc "github.com/exf1kzz/go-labs-avito/internal/usecase/trip/finish"
)

func TestFinishTripOutboxIntegration(t *testing.T) {
	ctx, pool, trips := setupRepository(t)
	manager := transaction.NewTransactionManager(pool)

	recorder := tripevents.NewOutboxWriter(
		outboxrepo.New(manager),
		time.Now,
	)
	finisher := finishuc.New(trips, manager, recorder)

	tests := []struct {
		name        string
		rollback    bool
		wantStatus  domaintrip.TripStatus
		wantEvents  int
		wantHistory int
	}{
		{
			name:        "commit",
			wantStatus:  domaintrip.CompletedStatus,
			wantEvents:  1,
			wantHistory: 2,
		},
		{
			name:        "rollback",
			rollback:    true,
			wantStatus:  domaintrip.ActiveStatus,
			wantEvents:  0,
			wantHistory: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			trip := newTestTrip(uuid.New())
			cleanupTrip(t, pool, trip.ID)

			t.Cleanup(func() {
				cleanupCtx, cancel := context.WithTimeout(
					context.Background(),
					5*time.Second,
				)
				defer cancel()

				_, err := pool.Exec(
					cleanupCtx,
					"DELETE FROM outbox_events WHERE aggregate_id = $1",
					trip.ID,
				)
				assert.NoError(t, err)
			})

			require.NoError(t, trips.Create(ctx, trip))
			require.NoError(t, trips.AddStatusHistory(
				ctx,
				trip.ID,
				nil,
				domaintrip.ActiveStatus,
				nil,
				trip.StartedAt,
			))

			err := manager.Do(ctx, func(txCtx context.Context) error {
				if _, err := finisher.Execute(txCtx, trip.ID); err != nil {
					return err
				}

				if tt.rollback {
					return assert.AnError
				}

				return nil
			})

			if tt.rollback {
				require.ErrorIs(t, err, assert.AnError)
			} else {
				require.NoError(t, err)
			}

			stored, err := trips.GetByID(ctx, trip.ID)
			require.NoError(t, err)
			assert.Equal(t, tt.wantStatus, stored.Status)

			if tt.rollback {
				assert.Nil(t, stored.FinishedAt)
			} else {
				assert.NotNil(t, stored.FinishedAt)
			}

			var events int
			err = pool.QueryRow(
				ctx,
				"SELECT count(*) FROM outbox_events WHERE aggregate_id = $1",
				trip.ID,
			).Scan(&events)
			require.NoError(t, err)
			assert.Equal(t, tt.wantEvents, events)

			var history int
			err = pool.QueryRow(
				ctx,
				"SELECT count(*) FROM trip_status_history WHERE trip_id = $1",
				trip.ID,
			).Scan(&history)
			require.NoError(t, err)
			assert.Equal(t, tt.wantHistory, history)
		})
	}
}
