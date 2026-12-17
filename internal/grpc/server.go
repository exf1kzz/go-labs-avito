package transport

import (
	"fmt"
	"log/slog"

	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"

	tripv1 "github.com/exf1kzz/go-labs-avito/internal/generated/trip/v1"
	"github.com/exf1kzz/go-labs-avito/internal/grpc/interceptor"
)

type Server struct {
	*grpc.Server
	health *health.Server
}

func NewServer(
	service tripv1.TripServiceServer,
	logger *slog.Logger,
	tracerProvider trace.TracerProvider,
	meterProvider metric.MeterProvider,
) (*Server, error) {
	duration, err := meterProvider.Meter("trip-service/grpc").
		Float64Histogram("rpc.server.duration", metric.WithUnit("s"))
	if err != nil {
		return nil, fmt.Errorf("create RPC duration histogram: %w", err)
	}

	server := grpc.NewServer(
		grpc.ChainUnaryInterceptor(
			interceptor.Tracing(tracerProvider.Tracer("trip-service/grpc")),
			interceptor.Logging(logger),
			interceptor.Metrics(duration),
			interceptor.Recover(logger),
		),
	)

	tripv1.RegisterTripServiceServer(server, service)

	healthServer := health.NewServer()
	healthServer.SetServingStatus(
		tripv1.TripService_ServiceDesc.ServiceName,
		healthpb.HealthCheckResponse_SERVING,
	)
	healthpb.RegisterHealthServer(server, healthServer)

	reflection.Register(server)

	return &Server{
		Server: server,
		health: healthServer,
	}, nil
}

func (s *Server) GracefulStop() {
	s.health.Shutdown()
	s.Server.GracefulStop()
}

func (s *Server) Stop() {
	s.health.Shutdown()
	s.Server.Stop()
}
