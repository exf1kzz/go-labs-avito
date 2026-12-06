package interceptor_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"google.golang.org/grpc"
	"google.golang.org/grpc/status"

	"github.com/exf1kzz/go-labs-avito/internal/grpc/domainerror"
	"github.com/exf1kzz/go-labs-avito/internal/grpc/interceptor"
)

func TestLoggingInternalError(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))

	_, err := interceptor.Logging(logger)(
		t.Context(),
		nil,
		&grpc.UnaryServerInfo{FullMethod: getTripMethod},
		func(context.Context, any) (any, error) {
			return nil, domainerror.From(errors.New("database connection failed"))
		},
	)

	assert.Contains(t, logs.String(), "database connection failed")
	assert.Equal(t, "Internal server error", status.Convert(err).Message())
}
