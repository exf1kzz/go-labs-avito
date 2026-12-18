package container

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel/metric"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/exf1kzz/go-labs-avito/internal/config"
	pushgateway "github.com/exf1kzz/go-labs-avito/internal/gateway/push"
	"github.com/exf1kzz/go-labs-avito/internal/gateway/tripevents"
	pushv1 "github.com/exf1kzz/go-labs-avito/internal/generated/push/v1"
	transportgrpc "github.com/exf1kzz/go-labs-avito/internal/grpc"
	creategrpc "github.com/exf1kzz/go-labs-avito/internal/grpc/trip/create"
	finishgrpc "github.com/exf1kzz/go-labs-avito/internal/grpc/trip/finish"
	getgrpc "github.com/exf1kzz/go-labs-avito/internal/grpc/trip/get"
	positioncreategrpc "github.com/exf1kzz/go-labs-avito/internal/grpc/trip/position/create"
	positionlistgrpc "github.com/exf1kzz/go-labs-avito/internal/grpc/trip/position/list"
	transport "github.com/exf1kzz/go-labs-avito/internal/http"
	createhttp "github.com/exf1kzz/go-labs-avito/internal/http/trip/create"
	finishhttp "github.com/exf1kzz/go-labs-avito/internal/http/trip/finish"
	gethttp "github.com/exf1kzz/go-labs-avito/internal/http/trip/get"
	positioncreatehttp "github.com/exf1kzz/go-labs-avito/internal/http/trip/position/create"
	positionlisthttp "github.com/exf1kzz/go-labs-avito/internal/http/trip/position/list"
	kafkainfra "github.com/exf1kzz/go-labs-avito/internal/infra/kafka"
	"github.com/exf1kzz/go-labs-avito/internal/infra/postgres"
	"github.com/exf1kzz/go-labs-avito/internal/infra/postgres/transaction"
	"github.com/exf1kzz/go-labs-avito/internal/infra/ratelimit"
	"github.com/exf1kzz/go-labs-avito/internal/infra/retry"
	"github.com/exf1kzz/go-labs-avito/internal/infra/telemetry"
	triptelemetry "github.com/exf1kzz/go-labs-avito/internal/infra/telemetry/trip"
	outboxrepo "github.com/exf1kzz/go-labs-avito/internal/repository/outbox"
	triprepo "github.com/exf1kzz/go-labs-avito/internal/repository/trip"
	createuc "github.com/exf1kzz/go-labs-avito/internal/usecase/trip/create"
	finishuc "github.com/exf1kzz/go-labs-avito/internal/usecase/trip/finish"
	getuc "github.com/exf1kzz/go-labs-avito/internal/usecase/trip/get"
	positioncreateuc "github.com/exf1kzz/go-labs-avito/internal/usecase/trip/position/create"
	positionlistuc "github.com/exf1kzz/go-labs-avito/internal/usecase/trip/position/list"
	outboxworker "github.com/exf1kzz/go-labs-avito/internal/worker/outbox"
	"github.com/exf1kzz/go-labs-avito/internal/worker/positions"
)

type Container struct {
	Handler        http.Handler
	pool           *pgxpool.Pool
	Logger         *slog.Logger
	tracerProvider *sdktrace.TracerProvider
	meterProvider  *sdkmetric.MeterProvider
	PushGateway    *pushgateway.GRPCGateway
	pushConn       *grpc.ClientConn
	positionPool   *positions.Pool
	scannerCancel  context.CancelFunc
	scannerDone    chan struct{}
	scannerTicker  positions.Ticker
	GRPCServer     *transportgrpc.Server
	kafkaClient    *kgo.Client
	consumerClient *kgo.Client
	consumerCancel context.CancelFunc
	consumerDone   chan struct{}
	outboxCancel   context.CancelFunc
	outboxDone     chan struct{}
	outboxTicker   outboxworker.Ticker
}

func New(ctx context.Context, cfg config.Config) (*Container, error) {
	pushBackoff, err := retry.NewBackoff(cfg.Push.Backoff)
	if err != nil {
		return nil, fmt.Errorf("create push backoff: %w", err)
	}

	pushRetrier, err := retry.New(cfg.Push.MaxAttempts, pushBackoff, pushgateway.ClassifyError)
	if err != nil {
		return nil, fmt.Errorf("create push retrier: %w", err)
	}

	pushLimiter, err := ratelimit.New(
		cfg.Push.RateLimitRPS,
		cfg.Push.RateLimitBurst,
		time.Now,
	)
	if err != nil {
		return nil, fmt.Errorf("create push rate limiter: %w", err)
	}

	brokerBackoff, err := retry.NewBackoff(cfg.Broker.Backoff)
	if err != nil {
		return nil, fmt.Errorf("create broker backoff: %w", err)
	}

	brokerRetrier, err := retry.New(
		cfg.Broker.MaxAttempts,
		brokerBackoff,
		kafkainfra.ClassifyPublishError,
	)
	if err != nil {
		return nil, fmt.Errorf("create broker retrier: %w", err)
	}

	logger := telemetry.NewLogger(cfg.LogLevel)

	tracerProvider, err := telemetry.NewTracerProvider(ctx)
	if err != nil {
		return nil, fmt.Errorf("create tracer provider: %w", err)
	}

	meterProvider, err := telemetry.NewMeterProvider(ctx)
	if err != nil {
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cfg.ShutdownTimeout)
		defer cancel()

		return nil, errors.Join(
			fmt.Errorf("create meter provider: %w", err),
			tracerProvider.Shutdown(cleanupCtx),
		)
	}

	rateLimitDecisions, err := meterProvider.Meter("trip-service/push").Int64Counter("tripgo.ratelimit.decisions")
	if err != nil {
		cleanupCtx, cancel := context.WithTimeout(
			context.WithoutCancel(ctx),
			cfg.ShutdownTimeout,
		)
		defer cancel()

		return nil, errors.Join(
			fmt.Errorf("create rate limit decisions counter: %w", err),
			meterProvider.Shutdown(cleanupCtx),
			tracerProvider.Shutdown(cleanupCtx),
		)
	}

	activeRequests, err := meterProvider.Meter("trip-service/http").
		Int64UpDownCounter("http.server.active_requests", metric.WithUnit("{request}"))
	if err != nil {
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cfg.ShutdownTimeout)
		defer cancel()

		return nil, errors.Join(
			fmt.Errorf("create active requests counter: %w", err),
			meterProvider.Shutdown(cleanupCtx),
			tracerProvider.Shutdown(cleanupCtx),
		)
	}

	tripMeter := meterProvider.Meter("trip-service/trip")

	tripsCreated, err := tripMeter.Int64Counter("tripgo.trips.created")
	if err != nil {
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cfg.ShutdownTimeout)
		defer cancel()

		return nil, errors.Join(
			fmt.Errorf("create trips created counter: %w", err),
			meterProvider.Shutdown(cleanupCtx),
			tracerProvider.Shutdown(cleanupCtx),
		)
	}

	tripsCompleted, err := tripMeter.Int64Counter("tripgo.trips.completed")
	if err != nil {
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cfg.ShutdownTimeout)
		defer cancel()

		return nil, errors.Join(
			fmt.Errorf("create trips completed counter: %w", err),
			meterProvider.Shutdown(cleanupCtx),
			tracerProvider.Shutdown(cleanupCtx),
		)
	}

	positionsSaved, err := tripMeter.Int64Counter("tripgo.positions.saved")
	if err != nil {
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cfg.ShutdownTimeout)
		defer cancel()

		return nil, errors.Join(
			fmt.Errorf("create positions saved counter: %w", err),
			meterProvider.Shutdown(cleanupCtx),
			tracerProvider.Shutdown(cleanupCtx),
		)
	}

	staleChecks, err := tripMeter.Int64Counter("tripgo.stale_checks")
	if err != nil {
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cfg.ShutdownTimeout)
		defer cancel()

		return nil, errors.Join(
			fmt.Errorf("create stale checks counter: %w", err),
			meterProvider.Shutdown(cleanupCtx),
			tracerProvider.Shutdown(cleanupCtx),
		)
	}

	rpcDuration, err := meterProvider.Meter("trip-service/grpc-client").
		Float64Histogram("rpc.client.duration", metric.WithUnit("s"))
	if err != nil {
		cleanupCtx, cancel := context.WithTimeout(
			context.WithoutCancel(ctx),
			cfg.ShutdownTimeout,
		)
		defer cancel()

		return nil, errors.Join(
			fmt.Errorf("create RPC client duration histogram: %w", err),
			meterProvider.Shutdown(cleanupCtx),
			tracerProvider.Shutdown(cleanupCtx),
		)
	}

	pushConn, err := grpc.NewClient(
		cfg.Push.Address,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithUnaryInterceptor(telemetry.GRPCClient(
			tracerProvider.Tracer("trip-service/grpc-client"),
			rpcDuration,
			logger,
		)),
	)
	if err != nil {
		cleanupCtx, cancel := context.WithTimeout(
			context.WithoutCancel(ctx),
			cfg.ShutdownTimeout,
		)
		defer cancel()

		return nil, errors.Join(
			fmt.Errorf("create push connection: %w", err),
			meterProvider.Shutdown(cleanupCtx),
			tracerProvider.Shutdown(cleanupCtx),
		)
	}

	initialized := false
	defer func() {
		if !initialized {
			_ = pushConn.Close()
		}
	}()

	pushGateway := pushgateway.NewGRPC(
		pushv1.NewPushServiceClient(pushConn),
		cfg.Push.RequestTimeout,
		cfg.Push.TaskTimeout,
		pushRetrier,
		pushLimiter,
		rateLimitDecisions,
	)

	publishDuration, err := meterProvider.Meter("trip-service/kafka").
		Float64Histogram("messaging.publish.duration", metric.WithUnit("s"))
	if err != nil {
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cfg.ShutdownTimeout)
		defer cancel()

		return nil, errors.Join(
			fmt.Errorf("create publish duration histogram: %w", err),
			meterProvider.Shutdown(cleanupCtx),
			tracerProvider.Shutdown(cleanupCtx),
		)
	}

	kafkaClient, err := kafkainfra.NewProducerClient(
		cfg.Broker.Brokers,
		cfg.Broker.RequestTimeout,
	)
	if err != nil {
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cfg.ShutdownTimeout)
		defer cancel()

		return nil, errors.Join(
			err,
			meterProvider.Shutdown(cleanupCtx),
			tracerProvider.Shutdown(cleanupCtx),
		)
	}

	defer func() {
		if !initialized {
			kafkaClient.Close()
		}
	}()

	baseProducer := kafkainfra.NewProducer(
		kafkaClient,
		cfg.Broker.RequestTimeout,
		tracerProvider.Tracer("trip-service/kafka"),
		publishDuration,
	)

	producer := kafkainfra.NewRetryingProducer(
		baseProducer,
		brokerRetrier,
		cfg.Broker.PublishTimeout,
	)

	pool, err := postgres.NewPool(ctx, cfg.Database, tracerProvider, meterProvider)
	if err != nil {
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cfg.ShutdownTimeout)
		defer cancel()

		return nil, errors.Join(
			fmt.Errorf("create pool: %w", err),
			meterProvider.Shutdown(cleanupCtx),
			tracerProvider.Shutdown(cleanupCtx),
		)
	}

	txManager := transaction.NewTransactionManager(pool)
	tripRepository := triprepo.NewTripRepository(txManager)

	eventRecorder := tripevents.NewOutboxWriter(
		outboxrepo.New(txManager),
		time.Now,
	)

	positionPool, err := positions.NewPool(
		tripRepository,
		pushGateway,
		positions.PoolConfig{
			Workers:      cfg.Positions.Workers,
			QueueSize:    cfg.Positions.QueueSize,
			StaleAfter:   cfg.Positions.StaleAfter,
			QueryTimeout: cfg.Database.QueryTimeout,
			TaskTimeout:  cfg.Push.TaskTimeout,
		},
		time.Now,
		logger,
		meterProvider.Meter("trip-service/positions"),
		tracerProvider.Tracer("trip-service/positions"),
	)
	if err != nil {
		pool.Close()
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cfg.ShutdownTimeout)
		defer cancel()

		return nil, errors.Join(
			fmt.Errorf("create positions pool: %w", err),
			meterProvider.Shutdown(cleanupCtx),
			tracerProvider.Shutdown(cleanupCtx),
		)
	}

	timeout := cfg.Database.QueryTimeout

	createTripUsecase := createuc.New(tripRepository, txManager)

	createTrip := triptelemetry.NewObservedCreateTrip(
		createTripUsecase,
		tripsCreated,
		logger,
	)

	getTrip := getuc.New(tripRepository)

	finishTrip := triptelemetry.NewObservedFinishTrip(
		finishuc.New(tripRepository, txManager, eventRecorder),
		tripsCompleted,
		logger,
	)

	createPosition := triptelemetry.NewObservedCreatePosition(
		positioncreateuc.New(
			tripRepository,
			txManager,
			positionPool,
			time.Now,
		),
		positionsSaved,
		logger,
	)

	listPositions := positionlistuc.New(tripRepository)

	tripHandler := transport.NewServer(
		pool,
		createhttp.New(createTrip, timeout, logger),
		gethttp.New(getTrip, timeout, logger),
		finishhttp.New(finishTrip, timeout, logger),
		positioncreatehttp.New(createPosition, timeout, logger),
		positionlisthttp.New(listPositions, timeout, logger),
		timeout,
	)

	grpcService := transportgrpc.NewTripService(
		creategrpc.New(createTrip, timeout),
		getgrpc.New(getTrip, timeout),
		finishgrpc.New(finishTrip, timeout),
		positioncreategrpc.New(createPosition, timeout),
		positionlistgrpc.New(listPositions, timeout),
	)

	scanner := positions.New(
		tripRepository,
		positionPool,
		cfg.Positions.StaleAfter,
		cfg.Database.QueryTimeout,
		logger,
		staleChecks,
		tracerProvider.Tracer("trip-service/positions"),
	)

	scannerCtx, scannerCancel := context.WithCancel(context.WithoutCancel(ctx))
	scannerTicker := positions.NewSystemTicker(cfg.Positions.CheckInterval)
	scannerDone := make(chan struct{})

	go func() {
		defer close(scannerDone)
		scanner.Run(scannerCtx, scannerTicker)
	}()

	logger.Info("positions scanner started",
		"interval", cfg.Positions.CheckInterval,
	)

	app := &Container{
		Handler:        transport.New(tripHandler, logger, tracerProvider, meterProvider, activeRequests),
		pool:           pool,
		Logger:         logger,
		tracerProvider: tracerProvider,
		meterProvider:  meterProvider,
		PushGateway:    pushGateway,
		pushConn:       pushConn,
		positionPool:   positionPool,
		scannerCancel:  scannerCancel,
		scannerDone:    scannerDone,
		scannerTicker:  scannerTicker,
		kafkaClient:    kafkaClient,
	}

	grpcServer, err := transportgrpc.NewServer(
		grpcService,
		logger,
		tracerProvider,
		meterProvider,
	)
	if err != nil {
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cfg.ShutdownTimeout)
		defer cancel()

		return nil, errors.Join(fmt.Errorf("create grpc server: %w", err), app.Close(cleanupCtx))
	}

	app.GRPCServer = grpcServer

	if err := triptelemetry.RegisterActiveTrips(
		tripMeter,
		tripRepository,
		cfg.Database.QueryTimeout,
		logger,
	); err != nil {
		grpcServer.Stop()

		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cfg.ShutdownTimeout)
		defer cancel()

		return nil, errors.Join(err, app.Close(cleanupCtx))
	}

	if err := app.startConsumer(ctx, cfg, producer, createTripUsecase, txManager, tripsCreated); err != nil {
		grpcServer.Stop()

		cleanupCtx, cancel := context.WithTimeout(
			context.WithoutCancel(ctx),
			cfg.ShutdownTimeout,
		)
		defer cancel()

		return nil, errors.Join(err, app.Close(cleanupCtx))
	}

	if err := app.startOutbox(ctx, cfg, producer, txManager, brokerBackoff); err != nil {
		grpcServer.Stop()

		cleanupCtx, cancel := context.WithTimeout(
			context.WithoutCancel(ctx),
			cfg.ShutdownTimeout,
		)
		defer cancel()

		return nil, errors.Join(err, app.Close(cleanupCtx))
	}

	initialized = true
	return app, nil
}

func (c *Container) Close(ctx context.Context) error {
	c.Logger.Info("stopping positions scanner")
	c.scannerCancel()
	c.scannerTicker.Stop()

	c.StopConsumer()

	if err := c.stopOutbox(ctx); err != nil {
		c.positionPool.Close()
		c.positionPool.Abort()
		return err
	}

	if err := c.stopConsumer(ctx); err != nil {
		c.positionPool.Close()
		c.positionPool.Abort()
		return err
	}

	select {
	case <-c.scannerDone:
		c.Logger.Info("positions scanner stopped")
	case <-ctx.Done():
		c.positionPool.Close()
		c.positionPool.Abort()
		return fmt.Errorf("stop positions scanner: %w", ctx.Err())
	}

	c.Logger.Info("draining position workers")
	c.positionPool.Close()

	workersDone := make(chan struct{})
	go func() {
		c.positionPool.Wait()
		close(workersDone)
	}()

	select {
	case <-workersDone:
		c.Logger.Info("position workers stopped")
	case <-ctx.Done():
		c.positionPool.Abort()
		select {
		case <-workersDone:
			c.Logger.Info("position workers stopped after cancellation")
		default:
			return fmt.Errorf("drain position workers: %w", ctx.Err())
		}
	}

	pushErr := c.pushConn.Close()

	metricsErr := c.meterProvider.Shutdown(ctx)
	c.kafkaClient.Close()
	c.pool.Close()

	return errors.Join(
		pushErr,
		metricsErr,
		c.tracerProvider.Shutdown(ctx),
	)
}
