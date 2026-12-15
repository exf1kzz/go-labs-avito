package push

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"

	pushv1 "github.com/exf1kzz/go-labs-avito/internal/generated/push/v1"
	"github.com/exf1kzz/go-labs-avito/internal/infra/retry"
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
	taskTimeout    time.Duration
	retrier        *retry.Retrier
}

func NewGRPC(
	client pushClient,
	requestTimeout time.Duration,
	taskTimeout time.Duration,
	retrier *retry.Retrier,
) *GRPCGateway {
	return &GRPCGateway{
		client:         client,
		requestTimeout: requestTimeout,
		taskTimeout:    taskTimeout,
		retrier:        retrier,
	}
}

func (g *GRPCGateway) RequestPosition(
	ctx context.Context,
	driverID uuid.UUID,
	tripID uuid.UUID,
) error {
	ctx, cancel := context.WithTimeout(ctx, g.taskTimeout)
	defer cancel()

	request := &pushv1.SendPushRequest{
		RequestId:   uuid.NewString(),
		RecipientId: driverID.String(),
		Kind:        pushv1.PushKind_PUSH_KIND_REQUEST_POSITION,
		Data:        map[string]string{"trip_id": tripID.String()},
	}

	err := g.retrier.Do(ctx, func(attemptCtx context.Context) error {
		attemptCtx, cancel := context.WithTimeout(
			attemptCtx,
			g.requestTimeout,
		)
		defer cancel()

		_, err := g.client.SendPush(attemptCtx, request)
		return err
	})
	if err != nil {
		return fmt.Errorf("send position request: %w", err)
	}

	return nil
}
