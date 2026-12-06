package kafka

import (
	"context"
	"fmt"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel/attribute"
	otelcodes "go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

type Producer struct {
	client         producerClient
	requestTimeout time.Duration
	tracer         trace.Tracer
	duration       metric.Float64Histogram
}

func NewProducer(
	client producerClient,
	requestTimeout time.Duration,
	tracer trace.Tracer,
	duration metric.Float64Histogram,
) *Producer {
	return &Producer{
		client:         client,
		requestTimeout: requestTimeout,
		tracer:         tracer,
		duration:       duration,
	}
}

func (p *Producer) Publish(ctx context.Context, record *kgo.Record) (err error) {
	ctx, cancel := context.WithTimeout(ctx, p.requestTimeout)
	defer cancel()

	start := time.Now()
	ctx, span := p.tracer.Start(
		ctx,
		"publish",
		trace.WithSpanKind(trace.SpanKindProducer),
		trace.WithAttributes(
			attribute.String("messaging.system", "kafka"),
			attribute.String("messaging.destination.name", record.Topic),
		),
	)
	defer func() {
		p.duration.Record(
			ctx,
			time.Since(start).Seconds(),
			metric.WithAttributes(
				attribute.String("messaging.destination.name", record.Topic),
			),
		)

		if err != nil {
			err = fmt.Errorf("publish to %s: %w", record.Topic, err)
			span.RecordError(err)
			span.SetStatus(otelcodes.Error, err.Error())
		}
		span.End()
	}()

	if err := ctx.Err(); err != nil {
		return err
	}

	carrier := propagation.MapCarrier{}
	propagation.TraceContext{}.Inject(ctx, carrier)
	for key, value := range carrier {
		setRecordHeader(record, key, value)
	}
	record.Context = ctx

	result := make(chan error, 1)
	p.client.TryProduce(ctx, record, func(_ *kgo.Record, publishErr error) {
		result <- publishErr
	})

	select {
	case err := <-result:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func setRecordHeader(record *kgo.Record, key, value string) {
	for i := range record.Headers {
		if record.Headers[i].Key == key {
			record.Headers[i].Value = []byte(value)
			return
		}
	}

	record.Headers = append(record.Headers, kgo.RecordHeader{
		Key:   key,
		Value: []byte(value),
	})
}
