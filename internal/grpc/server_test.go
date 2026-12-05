package transport_test

import (
	"context"
	"io"
	"log/slog"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metricnoop "go.opentelemetry.io/otel/metric/noop"
	tracenoop "go.opentelemetry.io/otel/trace/noop"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	tripv1 "github.com/exf1kzz/go-labs-avito/internal/generated/trip/v1"
	transportgrpc "github.com/exf1kzz/go-labs-avito/internal/grpc"
)

type panicTripService struct {
	tripv1.UnimplementedTripServiceServer
}

func (*panicTripService) GetTrip(context.Context, *tripv1.GetTripRequest) (*tripv1.Trip, error) {
	panic("test panic")
}

func TestServerRecoversPanic(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))

	server, err := transportgrpc.NewServer(
		&panicTripService{},
		logger,
		tracenoop.NewTracerProvider(),
		metricnoop.NewMeterProvider(),
	)
	require.NoError(t, err)

	listener := bufconn.Listen(1 << 20)
	serveDone := make(chan error, 1)

	go func() {
		serveDone <- server.Serve(listener)
	}()
	t.Cleanup(func() {
		server.Stop()
		assert.NoError(t, <-serveDone)
	})

	conn, err := grpc.NewClient(
		"passthrough:///test",
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return listener.DialContext(ctx)
		}),
	)
	require.NoError(t, err)
	t.Cleanup(func() {
		assert.NoError(t, conn.Close())
	})

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	_, err = tripv1.NewTripServiceClient(conn).GetTrip(
		ctx,
		&tripv1.GetTripRequest{},
	)

	assert.Equal(t, codes.Internal, status.Code(err))
	assert.Equal(t, "Internal server error", status.Convert(err).Message())

	health, err := healthpb.NewHealthClient(conn).Check(
		ctx,
		&healthpb.HealthCheckRequest{
			Service: tripv1.TripService_ServiceDesc.ServiceName,
		},
	)
	require.NoError(t, err)
	assert.Equal(t, healthpb.HealthCheckResponse_SERVING, health.GetStatus())
}
