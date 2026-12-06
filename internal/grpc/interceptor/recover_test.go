package interceptor_test

import (
	"bytes"
	"context"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/exf1kzz/go-labs-avito/internal/grpc/interceptor"
)

const getTripMethod = "/tripgo.trip.v1.TripService/GetTrip"

func TestRecoverPanic(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))

	handler := func(context.Context, any) (any, error) {
		panic("secret panic detail")
	}

	got, err := interceptor.Recover(logger)(
		t.Context(),
		nil,
		&grpc.UnaryServerInfo{FullMethod: getTripMethod},
		handler,
	)

	assert.Nil(t, got)
	assert.Equal(t, codes.Internal, status.Code(err))
	assert.Equal(t, "Internal server error", status.Convert(err).Message())
	assert.Contains(t, logs.String(), "secret panic detail")
}

func TestRecoverSuccess(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil))

	handler := func(context.Context, any) (any, error) {
		return "response", nil
	}

	got, err := interceptor.Recover(logger)(
		t.Context(),
		nil,
		&grpc.UnaryServerInfo{},
		handler,
	)

	require.NoError(t, err)
	assert.Equal(t, "response", got)
}
