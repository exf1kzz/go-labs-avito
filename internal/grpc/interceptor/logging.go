package interceptor

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func Logging(logger *slog.Logger) grpc.UnaryServerInterceptor {
	return func(
		ctx context.Context,
		request any,
		info *grpc.UnaryServerInfo,
		handler grpc.UnaryHandler,
	) (any, error) {
		start := time.Now()

		response, err := handler(ctx, request)
		code := status.Code(err)

		if code == codes.Internal {
			if cause := errors.Unwrap(err); cause != nil {
				logger.ErrorContext(ctx, "gRPC request failed",
					"method", info.FullMethod,
					"error", cause,
				)
			}
		}

		logger.InfoContext(ctx, "gRPC request handled",
			"method", info.FullMethod,
			"code", code.String(),
			"duration_ms", time.Since(start).Milliseconds(),
		)

		return response, err
	}
}
