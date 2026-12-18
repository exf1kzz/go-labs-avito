package outbox

import (
	"context"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/exf1kzz/go-labs-avito/internal/model"
)

type ObservedPublisher struct {
	next      eventPublisher
	published metric.Int64Counter
	age       metric.Float64Histogram
	now       func() time.Time
}

func NewObservedPublisher(
	next eventPublisher,
	published metric.Int64Counter,
	age metric.Float64Histogram,
	now func() time.Time,
) *ObservedPublisher {
	return &ObservedPublisher{
		next:      next,
		published: published,
		age:       age,
		now:       now,
	}
}

func (p *ObservedPublisher) Publish(ctx context.Context, event model.OutboxEvent) error {
	err := p.next.Publish(ctx, event)

	result := "ok"
	if err != nil {
		result = "error"
	}

	metricCtx := context.WithoutCancel(ctx)
	p.published.Add(metricCtx, 1, metric.WithAttributes(
		attribute.String("result", result),
	))

	if err == nil {
		age := p.now().Sub(event.CreatedAt).Seconds()
		p.age.Record(metricCtx, max(0, age))
	}

	return err
}
