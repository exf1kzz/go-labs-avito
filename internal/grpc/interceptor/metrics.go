package interceptor

import (
	"context"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"google.golang.org/grpc"
	"google.golang.org/grpc/status"
)

func Metrics(duration metric.Float64Histogram) grpc.UnaryServerInterceptor {
	return func(
		ctx context.Context,
		request any,
		info *grpc.UnaryServerInfo,
		handler grpc.UnaryHandler,
	) (any, error) {
		start := time.Now()

		response, err := handler(ctx, request)

		duration.Record(
			ctx,
			time.Since(start).Seconds(),
			metric.WithAttributes(
				attribute.String("rpc.method", info.FullMethod),
				attribute.Int("rpc.grpc.status_code", int(status.Code(err))),
			),
		)

		return response, err
	}
}
