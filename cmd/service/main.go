package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"google.golang.org/grpc"

	"github.com/exf1kzz/go-labs-avito/internal/config"
	"github.com/exf1kzz/go-labs-avito/internal/container"
	"github.com/exf1kzz/go-labs-avito/internal/infra/telemetry"
)

func main() {
	if err := runWithSignal(); err != nil {
		telemetry.NewLogger("error").Error("service failed", "error", err)
		os.Exit(1)
	}
}

func runWithSignal() error {
	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	return run(ctx)
}

func run(ctx context.Context) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	httpListener, err := net.Listen("tcp", cfg.HTTP.Address)
	if err != nil {
		return fmt.Errorf("listen HTTP: %w", err)
	}
	defer func() {
		_ = httpListener.Close()
	}()

	grpcListener, err := net.Listen("tcp", cfg.GRPC.Address)
	if err != nil {
		return fmt.Errorf("listen gRPC: %w", err)
	}
	defer func() {
		_ = grpcListener.Close()
	}()

	app, err := container.New(ctx, cfg)
	if err != nil {
		return fmt.Errorf("build container: %w", err)
	}

	httpServer := &http.Server{
		Addr:              cfg.HTTP.Address,
		Handler:           app.Handler,
		ReadTimeout:       cfg.HTTP.ReadTimeout,
		ReadHeaderTimeout: cfg.HTTP.ReadHeaderTimeout,
		WriteTimeout:      cfg.HTTP.WriteTimeout,
		IdleTimeout:       cfg.HTTP.IdleTimeout,
	}

	serverErrors := make(chan error, 2)

	go func() {
		err := httpServer.Serve(httpListener)
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
		if err != nil {
			err = fmt.Errorf("serve HTTP: %w", err)
		}
		serverErrors <- err
	}()

	go func() {
		err := app.GRPCServer.Serve(grpcListener)
		if errors.Is(err, grpc.ErrServerStopped) {
			err = nil
		}
		if err != nil {
			err = fmt.Errorf("serve gRPC: %w", err)
		}
		serverErrors <- err
	}()

	app.Logger.Info("HTTP server listening", "address", cfg.HTTP.Address)
	app.Logger.Info("gRPC server listening", "address", cfg.GRPC.Address)

	var serveErr error
	stopped := 0

	select {
	case serveErr = <-serverErrors:
		stopped++
	case <-ctx.Done():
		app.Logger.Info("shutdown signal received")
	}

	shutdownCtx, cancel := context.WithTimeout(
		context.Background(),
		cfg.ShutdownTimeout,
	)
	defer cancel()

	app.StopConsumer()

	grpcStopped := make(chan struct{})
	go func() {
		app.GRPCServer.GracefulStop()
		close(grpcStopped)
	}()

	var httpErr error
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		httpErr = errors.Join(fmt.Errorf("shutdown HTTP: %w", err), httpServer.Close())
	} else {
		app.Logger.Info("HTTP server stopped")
	}

	var grpcErr error
	select {
	case <-grpcStopped:
		app.Logger.Info("gRPC server stopped")
	case <-shutdownCtx.Done():
		app.GRPCServer.Stop()
		grpcErr = fmt.Errorf("shutdown gRPC: %w", shutdownCtx.Err())
	}

	for stopped < 2 && shutdownCtx.Err() == nil {
		select {
		case err := <-serverErrors:
			serveErr = errors.Join(serveErr, err)
			stopped++
		case <-shutdownCtx.Done():
		}
	}

	closeResult := make(chan error, 1)
	go func() {
		closeResult <- app.Close(shutdownCtx)
	}()

	var closeErr error
	select {
	case closeErr = <-closeResult:
	case <-shutdownCtx.Done():
		closeErr = fmt.Errorf(
			"shutdown timeout exceeded; forcing exit: %w",
			shutdownCtx.Err(),
		)
	}

	return errors.Join(serveErr, httpErr, grpcErr, closeErr, shutdownCtx.Err())
}
