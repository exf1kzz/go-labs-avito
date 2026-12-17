package push

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"

	pushv1 "github.com/exf1kzz/go-labs-avito/internal/generated/push/v1"
)

//go:generate go tool mockgen -source=grpc.go -destination=grpc_mocks_test.go -package=push_test
type pushClient interface {
	SendPush(
		context.Context,
		*pushv1.SendPushRequest,
		...grpc.CallOption,
	) (*pushv1.SendPushResponse, error)
}

type GRPCGateway struct {
	client         pushClient
	requestTimeout time.Duration
}

func NewGRPC(client pushClient, requestTimeout time.Duration) *GRPCGateway {
	return &GRPCGateway{
		client:         client,
		requestTimeout: requestTimeout,
	}
}

func (g *GRPCGateway) RequestPosition(
	ctx context.Context,
	driverID uuid.UUID,
	tripID uuid.UUID,
) error {
	ctx, cancel := context.WithTimeout(ctx, g.requestTimeout)
	defer cancel()

	_, err := g.client.SendPush(ctx, &pushv1.SendPushRequest{
		RequestId:   uuid.NewString(),
		RecipientId: driverID.String(),
		Kind:        pushv1.PushKind_PUSH_KIND_REQUEST_POSITION,
		Data:        map[string]string{"trip_id": tripID.String()},
	})
	if err != nil {
		return fmt.Errorf("send position request: %w", err)
	}

	return nil
}
