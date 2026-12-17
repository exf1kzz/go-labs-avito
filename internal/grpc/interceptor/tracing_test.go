package interceptor_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"

	"github.com/exf1kzz/go-labs-avito/internal/grpc/interceptor"
)

func TestTracingContinuesRemoteTrace(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(
		sdktrace.WithSpanProcessor(recorder),
	)
	t.Cleanup(func() {
		assert.NoError(t, provider.Shutdown(context.Background()))
	})

	ctx := metadata.NewIncomingContext(t.Context(), metadata.Pairs(
		"traceparent", "00-00000000000000000000000000000001-0000000000000001-01",
	))

	_, err := interceptor.Tracing(provider.Tracer("test"))(
		ctx,
		nil,
		&grpc.UnaryServerInfo{FullMethod: getTripMethod},
		func(context.Context, any) (any, error) {
			return nil, nil
		},
	)
	require.NoError(t, err)

	spans := recorder.Ended()
	require.Len(t, spans, 1)
	assert.Equal(t, "00000000000000000000000000000001", spans[0].SpanContext().TraceID().String())
	assert.Equal(t, "0000000000000001", spans[0].Parent().SpanID().String())
}
