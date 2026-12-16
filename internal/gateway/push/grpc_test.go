package push_test

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metricnoop "go.opentelemetry.io/otel/metric/noop"
	"go.uber.org/goleak"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/exf1kzz/go-labs-avito/internal/gateway/push"
	pushv1 "github.com/exf1kzz/go-labs-avito/internal/generated/push/v1"
	"github.com/exf1kzz/go-labs-avito/internal/infra/ratelimit"
	"github.com/exf1kzz/go-labs-avito/internal/infra/retry"
)

func TestGRPCRequestPosition(t *testing.T) {
	client := NewMockpushClient(gomock.NewController(t))
	driverID := uuid.New()
	tripID := uuid.New()

	client.EXPECT().
		SendPush(gomock.Any(), gomock.Any()).
		DoAndReturn(func(
			ctx context.Context,
			request *pushv1.SendPushRequest,
			_ ...grpc.CallOption,
		) (*pushv1.SendPushResponse, error) {
			_, hasDeadline := ctx.Deadline()
			assert.True(t, hasDeadline)

			_, err := uuid.Parse(request.RequestId)
			assert.NoError(t, err)
			assert.Equal(t, driverID.String(), request.RecipientId)
			assert.Equal(t, pushv1.PushKind_PUSH_KIND_REQUEST_POSITION, request.Kind)
			assert.Equal(t, map[string]string{"trip_id": tripID.String()}, request.Data)

			return &pushv1.SendPushResponse{}, nil
		})

	gateway := newPushGateway(t, client, 1, 100)

	require.NoError(t, gateway.RequestPosition(
		context.Background(),
		driverID,
		tripID,
	))
}

func TestGRPCRequestPositionErrors(t *testing.T) {
	for _, code := range []codes.Code{
		codes.Unavailable,
		codes.DeadlineExceeded,
		codes.ResourceExhausted,
	} {
		t.Run(code.String(), func(t *testing.T) {
			client := NewMockpushClient(gomock.NewController(t))
			client.EXPECT().
				SendPush(gomock.Any(), gomock.Any()).
				Return(nil, status.Error(code, "push request failed"))

			gateway := newPushGateway(t, client, 1, 100)

			err := gateway.RequestPosition(t.Context(), uuid.New(), uuid.New())

			assert.Equal(t, code, status.Code(err))
		})
	}
}

func TestGRPCRequestPositionRetries(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client := NewMockpushClient(gomock.NewController(t))

		temporaryErr := status.Error(codes.Unavailable, "unavailable")

		gomock.InOrder(
			client.EXPECT().SendPush(gomock.Any(), gomock.Any()).Return(nil, temporaryErr),
			client.EXPECT().SendPush(gomock.Any(), gomock.Any()).Return(nil, temporaryErr),
			client.EXPECT().SendPush(gomock.Any(), gomock.Any()).Return(&pushv1.SendPushResponse{}, nil),
		)

		gateway := newPushGateway(t, client, 3, 100)

		started := time.Now()

		err := gateway.RequestPosition(
			t.Context(),
			uuid.New(),
			uuid.New(),
		)

		require.NoError(t, err)
		assert.Equal(t, 300*time.Millisecond, time.Since(started))
	})
}

func TestGRPCRequestPositionRateLimited(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client := NewMockpushClient(gomock.NewController(t))

		client.EXPECT().SendPush(gomock.Any(), gomock.Any()).
			Return(nil, status.Error(codes.Unavailable, "unavailable"))

		gateway := newPushGateway(t, client, 3, 1)

		err := gateway.RequestPosition(
			t.Context(),
			uuid.New(),
			uuid.New(),
		)

		require.ErrorIs(t, err, push.ErrRateLimited)
	})
}

func newPushRetrier(t *testing.T, attempts int) *retry.Retrier {
	t.Helper()

	backoff, err := retry.NewBackoff(retry.BackoffConfig{
		Initial:    100 * time.Millisecond,
		Max:        time.Second,
		Multiplier: 2,
		Jitter:     0,
	})
	require.NoError(t, err)

	retrier, err := retry.New(attempts, backoff, push.ClassifyError)
	require.NoError(t, err)

	return retrier
}

func newPushGateway(
	t *testing.T,
	client *MockpushClient,
	attempts int,
	burst int,
) *push.GRPCGateway {
	t.Helper()

	limiter, err := ratelimit.New(1, burst, time.Now)
	require.NoError(t, err)

	decisions, err := metricnoop.NewMeterProvider().Meter("test").Int64Counter("tripgo.ratelimit.decisions")
	require.NoError(t, err)

	return push.NewGRPC(
		client,
		time.Second,
		3*time.Second,
		newPushRetrier(t, attempts),
		limiter,
		decisions,
	)
}

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}
