//go:build integration

package trip_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCountActiveIntegration(t *testing.T) {
	ctx, pool, repo := setupRepository(t)

	baseline, err := repo.CountActive(ctx)
	require.NoError(t, err)

	trip := newTestTrip(uuid.New())
	cleanupTrip(t, pool, trip.ID)
	require.NoError(t, repo.Create(ctx, trip))

	count, err := repo.CountActive(ctx)
	require.NoError(t, err)
	assert.Equal(t, baseline+1, count)

	_, err = repo.Finish(ctx, trip.ID, time.Now().UTC())
	require.NoError(t, err)

	count, err = repo.CountActive(ctx)
	require.NoError(t, err)
	assert.Equal(t, baseline, count)
}
