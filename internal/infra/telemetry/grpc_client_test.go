package telemetry_test

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metricnoop "go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"

	pushv1 "github.com/exf1kzz/go-labs-avito/internal/generated/push/v1"
	"github.com/exf1kzz/go-labs-avito/internal/infra/telemetry"
)

const traceparentHeader = "traceparent"

func TestGRPCClientPropagatesTrace(t *testing.T) {
	provider := sdktrace.NewTracerProvider()
	t.Cleanup(func() {
		assert.NoError(t, provider.Shutdown(context.Background()))
	})

	tracer := provider.Tracer("test")
	ctx, parent := tracer.Start(t.Context(), "parent")
	defer parent.End()

	original := metadata.Pairs("x-test", "value")
	ctx = metadata.NewOutgoingContext(ctx, original)

	duration, err := metricnoop.NewMeterProvider().Meter("test").Float64Histogram("rpc.client.duration")
	require.NoError(t, err)

	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))

	invoke := func(
		ctx context.Context,
		_ string,
		_, _ any,
		_ *grpc.ClientConn,
		_ ...grpc.CallOption,
	) error {
		md, _ := metadata.FromOutgoingContext(ctx)
		assert.Equal(t, []string{"value"}, md.Get("x-test"))
		require.Len(t, md.Get(traceparentHeader), 1)

		extracted := propagation.TraceContext{}.Extract(
			context.Background(),
			propagation.MapCarrier{
				traceparentHeader: md.Get(traceparentHeader)[0],
			},
		)
		remote := trace.SpanContextFromContext(extracted)

		assert.Equal(t, parent.SpanContext().TraceID(), remote.TraceID())
		assert.Equal(t, trace.SpanContextFromContext(ctx).SpanID(), remote.SpanID())

		return nil
	}

	err = telemetry.GRPCClient(tracer, duration, logger)(
		ctx,
		pushv1.PushService_SendPush_FullMethodName,
		nil,
		nil,
		nil,
		invoke,
	)

	require.NoError(t, err)
	assert.Empty(t, original.Get(traceparentHeader))
}
