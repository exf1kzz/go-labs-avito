//go:build integration

package tripcommands_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"
	metricnoop "go.opentelemetry.io/otel/metric/noop"
	tracenoop "go.opentelemetry.io/otel/trace/noop"

	"github.com/exf1kzz/go-labs-avito/internal/config"
	"github.com/exf1kzz/go-labs-avito/internal/consumer/tripcommands"
	domaintrip "github.com/exf1kzz/go-labs-avito/internal/domain/trip"
	kafkainfra "github.com/exf1kzz/go-labs-avito/internal/infra/kafka"
	"github.com/exf1kzz/go-labs-avito/internal/infra/postgres/transaction"
	"github.com/exf1kzz/go-labs-avito/internal/model"
	"github.com/exf1kzz/go-labs-avito/internal/repository/processedcommands"
	triprepo "github.com/exf1kzz/go-labs-avito/internal/repository/trip"
	createuc "github.com/exf1kzz/go-labs-avito/internal/usecase/trip/create"
	"github.com/exf1kzz/go-labs-avito/internal/usecase/trip/createcommand"
)

func TestKafkaCreatesTripIntegration(t *testing.T) {
	cfg, err := config.Load()
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, cfg.Database.URL)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	producerClient, err := kafkainfra.NewProducerClient(
		cfg.Broker.Brokers,
		cfg.Broker.RequestTimeout,
	)
	require.NoError(t, err)
	t.Cleanup(producerClient.Close)

	admin := kadm.NewClient(producerClient)
	suffix := uuid.NewString()
	topic := "test-tripcommands-" + suffix
	dlqTopic := topic + "-dlq"
	group := topic + "-group"

	for _, name := range []string{topic, dlqTopic} {
		_, err := admin.CreateTopic(ctx, 1, 1, nil, name)
		require.NoError(t, err)

		t.Cleanup(func() {
			cleanupCtx, cleanupCancel := context.WithTimeout(
				context.Background(),
				cfg.ShutdownTimeout,
			)
			defer cleanupCancel()

			_, err := admin.DeleteTopic(cleanupCtx, name)
			assert.NoError(t, err)
		})
	}

	input := model.CreateTripInput{
		UserID:     uuid.New(),
		DriverID:   uuid.New(),
		StartPoint: domaintrip.Point{Latitude: 55.75, Longitude: 37.61},
		EndPoint:   domaintrip.Point{Latitude: 55.76, Longitude: 37.62},
		Price:      1000,
	}
	commandID := uuid.New()

	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(
			context.Background(),
			cfg.ShutdownTimeout,
		)
		defer cleanupCancel()

		query, args, err := sq.Delete("trips").
			Where(sq.Eq{"driver_id": input.DriverID}).
			PlaceholderFormat(sq.Dollar).
			ToSql()
		if !assert.NoError(t, err) {
			return
		}

		_, err = pool.Exec(cleanupCtx, query, args...)
		assert.NoError(t, err)
	})

	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(
			context.Background(),
			cfg.ShutdownTimeout,
		)
		defer cleanupCancel()

		_, err := admin.DeleteGroup(cleanupCtx, group)
		if !errors.Is(err, kerr.GroupIDNotFound) {
			assert.NoError(t, err)
		}
	})

	meter := metricnoop.NewMeterProvider().Meter("tripcommands-integration")
	consumed, err := meter.Int64Counter("tripgo.commands.consumed")
	require.NoError(t, err)

	duration, err := meter.Float64Histogram("messaging.publish.duration")
	require.NoError(t, err)

	tracer := tracenoop.NewTracerProvider().Tracer("tripcommands-integration")
	producer := kafkainfra.NewProducer(
		producerClient,
		cfg.Broker.RequestTimeout,
		tracer,
		duration,
	)

	manager := transaction.NewTransactionManager(pool)
	uc := createcommand.New(
		createuc.New(triprepo.NewTripRepository(manager), manager),
		processedcommands.New(manager),
		manager,
	)

	handler := tripcommands.New(
		uc,
		producer,
		tripcommands.Config{
			DLQTopic:     dlqTopic,
			QueryTimeout: cfg.Database.QueryTimeout,
		},
		tracer,
		consumed,
		slog.New(slog.NewJSONHandler(io.Discard, nil)),
		time.Now,
	)

	consumerConfig := kafkainfra.ConsumerConfig{
		Workers:        cfg.Broker.Consumer.Workers,
		BatchSize:      cfg.Broker.Consumer.BatchSize,
		MessageTimeout: cfg.Broker.Consumer.MessageTimeout,
		RequestTimeout: cfg.Broker.RequestTimeout,
	}

	client, err := kafkainfra.NewConsumerClient(
		cfg.Broker.Brokers,
		topic,
		group,
		consumerConfig,
	)
	require.NoError(t, err)
	t.Cleanup(client.CloseAllowingRebalance)

	consumer, err := kafkainfra.NewConsumer(
		client,
		handler,
		consumerConfig,
		slog.New(slog.NewJSONHandler(io.Discard, nil)),
	)
	require.NoError(t, err)

	consumerCtx, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		consumer.Run(consumerCtx)
	}()

	t.Cleanup(func() {
		stop()

		timer := time.NewTimer(cfg.ShutdownTimeout)
		defer timer.Stop()

		select {
		case <-done:
		case <-timer.C:
			t.Error("consumer shutdown timed out")
		}
	})

	body, err := json.Marshal(map[string]any{
		"command_id": commandID,
		"user_id":    input.UserID,
		"driver_id":  input.DriverID,
		"start_point": map[string]float64{
			"latitude":  input.StartPoint.Latitude,
			"longitude": input.StartPoint.Longitude,
		},
		"end_point": map[string]float64{
			"latitude":  input.EndPoint.Latitude,
			"longitude": input.EndPoint.Longitude,
		},
		"price":     input.Price,
		"issued_at": time.Now().UTC(),
	})
	require.NoError(t, err)

	for _, value := range [][]byte{[]byte("{"), body, body} {
		err := producer.Publish(ctx, &kgo.Record{
			Topic: topic,
			Key:   []byte(input.DriverID.String()),
			Value: value,
			Headers: []kgo.RecordHeader{
				{Key: "content-type", Value: []byte("application/json")},
			},
		})
		require.NoError(t, err)
	}

	require.EventuallyWithT(t, func(collect *assert.CollectT) {
		requestCtx, requestCancel := context.WithTimeout(ctx, cfg.Broker.RequestTimeout)
		defer requestCancel()

		offsets, err := admin.FetchOffsetsForTopics(requestCtx, group, topic)
		if !assert.NoError(collect, err) {
			return
		}

		offset, ok := offsets.Lookup(topic, 0)
		if !assert.True(collect, ok) {
			return
		}

		assert.Equal(collect, int64(3), offset.At)
	}, 25*time.Second, 200*time.Millisecond)

	query, args, err := sq.Select(
		"t.user_id",
		"t.driver_id",
		"t.start_latitude",
		"t.start_longitude",
		"t.end_latitude",
		"t.end_longitude",
		"t.price",
		"t.status",
	).
		From("processed_commands c").
		Join("trips t ON t.id = c.trip_id").
		Where(sq.Eq{"c.command_id": commandID}).
		PlaceholderFormat(sq.Dollar).
		ToSql()
	require.NoError(t, err)

	var got model.CreateTripInput
	var status domaintrip.TripStatus
	err = pool.QueryRow(ctx, query, args...).Scan(
		&got.UserID,
		&got.DriverID,
		&got.StartPoint.Latitude,
		&got.StartPoint.Longitude,
		&got.EndPoint.Latitude,
		&got.EndPoint.Longitude,
		&got.Price,
		&status,
	)
	require.NoError(t, err)
	assert.Equal(t, input, got)
	assert.Equal(t, domaintrip.ActiveStatus, status)

	offsets, err := admin.ListEndOffsets(ctx, dlqTopic)
	require.NoError(t, err)
	require.NoError(t, offsets.Error())
	assert.Equal(t, int64(1), offsets[dlqTopic][0].Offset)
}
