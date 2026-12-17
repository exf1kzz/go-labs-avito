package push_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/exf1kzz/go-labs-avito/internal/gateway/push"
	pushv1 "github.com/exf1kzz/go-labs-avito/internal/generated/push/v1"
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

	gateway := push.NewGRPC(client, time.Second)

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

			gateway := push.NewGRPC(client, time.Second)

			err := gateway.RequestPosition(t.Context(), uuid.New(), uuid.New())

			assert.Equal(t, code, status.Code(err))
		})
	}
}
