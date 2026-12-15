package push

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"google.golang.org/grpc"

	pushv1 "github.com/exf1kzz/go-labs-avito/internal/generated/push/v1"
	"github.com/exf1kzz/go-labs-avito/internal/infra/ratelimit"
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

var ErrRateLimited = errors.New("push rate limit exceeded")

type GRPCGateway struct {
	client         pushClient
	requestTimeout time.Duration
	taskTimeout    time.Duration
	retrier        *retry.Retrier
	limiter        *ratelimit.Limiter
	decisions      metric.Int64Counter
}

func NewGRPC(
	client pushClient,
	requestTimeout time.Duration,
	taskTimeout time.Duration,
	retrier *retry.Retrier,
	limiter *ratelimit.Limiter,
	decisions metric.Int64Counter,
) *GRPCGateway {
	return &GRPCGateway{
		client:         client,
		requestTimeout: requestTimeout,
		taskTimeout:    taskTimeout,
		retrier:        retrier,
		limiter:        limiter,
		decisions:      decisions,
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
		if !g.limiter.Allow() {
			g.decisions.Add(attemptCtx, 1, metric.WithAttributes(
				attribute.String("result", "rejected"),
			))
			return ErrRateLimited
		}

		g.decisions.Add(attemptCtx, 1, metric.WithAttributes(
			attribute.String("result", "allowed"),
		))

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
