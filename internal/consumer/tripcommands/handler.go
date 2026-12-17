package tripcommands

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel/attribute"
	otelcodes "go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

type Config struct {
	DLQTopic     string
	QueryTimeout time.Duration
}

type Handler struct {
	usecase  commandUsecase
	producer producer
	config   Config
	tracer   trace.Tracer
	consumed metric.Int64Counter
	logger   *slog.Logger
	now      func() time.Time
}

func New(
	usecase commandUsecase,
	producer producer,
	config Config,
	tracer trace.Tracer,
	consumed metric.Int64Counter,
	logger *slog.Logger,
	now func() time.Time,
) *Handler {
	return &Handler{
		usecase:  usecase,
		producer: producer,
		config:   config,
		tracer:   tracer,
		consumed: consumed,
		logger:   logger,
		now:      now,
	}
}

func (h *Handler) Handle(ctx context.Context, record *kgo.Record) (err error) {
	carrier := propagation.MapCarrier{}
	for _, header := range record.Headers {
		carrier.Set(header.Key, string(header.Value))
	}

	ctx = propagation.TraceContext{}.Extract(ctx, carrier)
	ctx, span := h.tracer.Start(
		ctx,
		"consume",
		trace.WithSpanKind(trace.SpanKindConsumer),
		trace.WithAttributes(
			attribute.String("messaging.system", "kafka"),
			attribute.String("messaging.destination.name", record.Topic),
			attribute.Int("messaging.kafka.partition", int(record.Partition)),
		),
	)
	defer func() {
		if err != nil {
			span.RecordError(err)
			span.SetStatus(otelcodes.Error, err.Error())
		}
		span.End()
	}()

	command, processingErr := decodeCommand(record.Value)
	reason := "invalid_message"

	if processingErr == nil {
		queryCtx, cancel := context.WithTimeout(ctx, h.config.QueryTimeout)
		result, executeErr := h.usecase.Execute(
			queryCtx,
			command.CommandID,
			command.input(),
		)
		cancel()

		processingErr = executeErr
		reason = "processing_failed"

		if processingErr == nil {
			outcome := "ok"
			if result.Duplicate {
				outcome = "duplicate"
			}

			h.recordResult(ctx, outcome)
			return nil
		}
	}

	span.RecordError(processingErr)
	span.SetStatus(otelcodes.Error, processingErr.Error())

	if err := h.sendToDLQ(ctx, record, reason, processingErr); err != nil {
		return err
	}

	h.recordResult(ctx, "dlq")
	return nil
}

func (h *Handler) recordResult(ctx context.Context, result string) {
	h.consumed.Add(ctx, 1, metric.WithAttributes(
		attribute.String("result", result),
	))
}

func (h *Handler) sendToDLQ(
	ctx context.Context,
	record *kgo.Record,
	reason string,
	cause error,
) error {
	dlq := &kgo.Record{
		Topic: h.config.DLQTopic,
		Key:   record.Key,
		Value: record.Value,
	}

	dlq.Headers = make([]kgo.RecordHeader, 0, len(record.Headers)+6)
	dlq.Headers = append(dlq.Headers, record.Headers...)
	dlq.Headers = append(dlq.Headers,
		kgo.RecordHeader{
			Key:   "dlq.reason",
			Value: []byte(reason),
		},
		kgo.RecordHeader{
			Key:   "dlq.error",
			Value: []byte(cause.Error()),
		},
		kgo.RecordHeader{
			Key:   "dlq.original_topic",
			Value: []byte(record.Topic),
		},
		kgo.RecordHeader{
			Key:   "dlq.original_partition",
			Value: []byte(fmt.Sprint(record.Partition)),
		},
		kgo.RecordHeader{
			Key:   "dlq.original_offset",
			Value: []byte(fmt.Sprint(record.Offset)),
		},
		kgo.RecordHeader{
			Key:   "dlq.occurred_at",
			Value: []byte(h.now().UTC().Format(time.RFC3339Nano)),
		},
	)

	if err := h.producer.Publish(ctx, dlq); err != nil {
		return fmt.Errorf("publish command to DLQ: %w", err)
	}

	h.logger.ErrorContext(ctx, "command sent to DLQ",
		"topic", record.Topic,
		"partition", record.Partition,
		"offset", record.Offset,
		"reason", reason,
		"error", cause,
	)

	return nil
}
