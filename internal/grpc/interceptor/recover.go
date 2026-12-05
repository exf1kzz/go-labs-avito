package interceptor

import (
	"context"
	"fmt"
	"log/slog"
	"runtime/debug"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func Recover(logger *slog.Logger) grpc.UnaryServerInterceptor {
	return func(
		ctx context.Context,
		request any,
		info *grpc.UnaryServerInfo,
		handler grpc.UnaryHandler,
	) (response any, err error) {
		defer func() {
			if value := recover(); value != nil {
				logger.ErrorContext(ctx, "gRPC panic recovered",
					"method", info.FullMethod,
					"panic", fmt.Sprint(value),
					"stack", string(debug.Stack()),
				)

				response = nil
				err = status.Error(codes.Internal, "Internal server error")
			}
		}()

		return handler(ctx, request)
	}
}
