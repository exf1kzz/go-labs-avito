package telemetry

import (
	"context"
	"log/slog"
	"time"

	"go.opentelemetry.io/otel/attribute"
	otelcodes "go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func GRPCClient(
	tracer trace.Tracer,
	duration metric.Float64Histogram,
	logger *slog.Logger,
) grpc.UnaryClientInterceptor {
	propagator := propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	)

	return func(
		ctx context.Context,
		method string,
		request, response any,
		connection *grpc.ClientConn,
		invoke grpc.UnaryInvoker,
		options ...grpc.CallOption,
	) error {
		start := time.Now()

		ctx, span := tracer.Start(
			ctx,
			method,
			trace.WithSpanKind(trace.SpanKindClient),
			trace.WithAttributes(attribute.String("rpc.system", "grpc")),
		)
		defer span.End()

		md, _ := metadata.FromOutgoingContext(ctx)
		md = md.Copy()

		carrier := propagation.MapCarrier{}
		propagator.Inject(ctx, carrier)
		for key, value := range carrier {
			md.Set(key, value)
		}
		ctx = metadata.NewOutgoingContext(ctx, md)

		err := invoke(ctx, method, request, response, connection, options...)
		code := status.Code(err)

		attributes := []attribute.KeyValue{
			attribute.String("rpc.method", method),
			attribute.Int("rpc.grpc.status_code", int(code)),
		}

		span.SetAttributes(attributes...)
		if err != nil {
			span.RecordError(err)
			span.SetStatus(otelcodes.Error, code.String())
		}

		duration.Record(
			ctx,
			time.Since(start).Seconds(),
			metric.WithAttributes(attributes...),
		)

		logger.InfoContext(ctx, "gRPC client request handled",
			"method", method,
			"code", code.String(),
			"duration_ms", time.Since(start).Milliseconds(),
		)

		return err
	}
}
