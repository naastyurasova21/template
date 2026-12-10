package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"google.golang.org/grpc"

	"github.com/naastyurasova21/template/internal/config"
	"github.com/naastyurasova21/template/internal/container"
	"github.com/naastyurasova21/template/internal/infra/telemetry"
)

const otelShutdownTimeout = 5 * time.Second

func main() {
	if err := run(); err != nil {
		slog.Error("service failed", "err", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	logger := telemetry.NewLogger(cfg.LogLevel)
	slog.SetDefault(logger)

	var shutdownTimer *time.Timer

	defer func() {
		if shutdownTimer != nil {
			shutdownTimer.Stop()
		}
	}()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	shutdownOtel, err := telemetry.Init(ctx, cfg)
	if err != nil {
		return err
	}
	defer func() {
		otelCtx, cancel := context.WithTimeout(context.Background(), otelShutdownTimeout)
		defer cancel()

		if err := shutdownOtel(otelCtx); err != nil {
			logger.Error("otel shutdown failed", "err", err)
		}
	}()

	c, err := container.New(ctx, cfg, logger)
	if err != nil {
		return err
	}
	defer c.Pool.Close()
	defer func() {
		if err := c.PushClient.Close(); err != nil {
			logger.Error("close push client", "err", err)
		}
	}()
	defer func() {
		if err := c.KafkaProducer.Close(); err != nil {
			logger.Error("close kafka producer", "err", err)
		}
	}()

	defer func() {
		if err := c.KafkaDLQ.Close(); err != nil {
			logger.Error("close kafka dlq publisher", "err", err)
		}
	}()

	grpcListener, err := net.Listen("tcp", cfg.GRPCAddr)
	if err != nil {
		return fmt.Errorf("listen gRPC: %w", err)
	}
	defer grpcListener.Close()

	scannerCtx, stopScanner := context.WithCancel(context.Background())
	workersCtx, stopWorkers := context.WithCancel(context.Background())
	consumerCtx, stopConsumer := context.WithCancel(context.Background())

	defer stopScanner()
	defer stopWorkers()
	defer stopConsumer()

	scannerDone := make(chan struct{})
	workersDone := make(chan struct{})
	consumerDone := make(chan error, 1)

	go func() {
		defer close(scannerDone)
		logger.InfoContext(scannerCtx, "position scanner started")
		c.PositionScanner.Run(scannerCtx)
		logger.InfoContext(scannerCtx, "position scanner stopped")
	}()

	go func() {
		defer close(workersDone)
		logger.InfoContext(workersCtx, "position workers started", "workers", cfg.PositionWorkers)
		c.PositionWorkers.Run(workersCtx)
		logger.InfoContext(workersCtx, "position workers stopped")
	}()

	srvErr := make(chan error, 2)

	go func() {
		logger.InfoContext(
			consumerCtx,
			"kafka consumer started",
			"topic", cfg.TripCommandsTopic,
			"group_id", cfg.ConsumerGroup,
		)

		err := runConsumer(
			consumerCtx,
			c.KafkaConsumer.Run,
			logger,
			consumerRetryInterval,
		)

		logger.InfoContext(
			consumerCtx,
			"kafka consumer stopped",
		)

		consumerDone <- err
	}()
	go func() {
		logger.Info("http server starting", "addr", c.Server.Addr)

		if err := c.Server.ListenAndServe(); err != nil &&
			!errors.Is(err, http.ErrServerClosed) {
			srvErr <- fmt.Errorf("HTTP server: %w", err)
		}
	}()

	go func() {
		logger.Info("grpc server starting", "addr", cfg.GRPCAddr)

		if err := c.GRPCServer.Serve(grpcListener); err != nil &&
			!errors.Is(err, grpc.ErrServerStopped) {
			srvErr <- fmt.Errorf("gRPC server: %w", err)
		}
	}()

	var serveErr error

	select {
	case <-ctx.Done():
		logger.Info("shutdown signal received")
	case serveErr = <-srvErr:
		logger.Error("server failed", "err", serveErr)
	}

	shutdownCtx, cancel := context.WithTimeout(
		context.Background(),
		cfg.ShutdownTimeout,
	)
	defer cancel()

	shutdownTimer = time.AfterFunc(cfg.ShutdownTimeout, func() {
		logger.Error("graceful shutdown timeout exceeded")
		os.Exit(1)
	})

	c.GRPCHealth.Shutdown()
	stopConsumer()

	grpcDone := make(chan error, 1)

	go func() {
		grpcDone <- stopGRPC(shutdownCtx, c.GRPCServer)
	}()

	httpErr := c.Server.Shutdown(shutdownCtx)
	if httpErr != nil {
		httpErr = fmt.Errorf("shutdown HTTP server: %w", httpErr)
	}

	grpcErr := <-grpcDone
	if grpcErr != nil {
		grpcErr = fmt.Errorf("shutdown gRPC server: %w", grpcErr)
	}

	positionsErr := stopPositions(
		shutdownCtx,
		stopScanner,
		scannerDone,
		c.PositionQueue,
		stopWorkers,
		workersDone,
	)

	consumerErr := <-consumerDone
	if consumerErr != nil {
		consumerErr = fmt.Errorf(
			"shutdown kafka consumer: %w",
			consumerErr,
		)
	}

	if httpErr == nil && grpcErr == nil &&
		positionsErr == nil && consumerErr == nil &&
		serveErr == nil {
		logger.Info("servers stopped")
	}

	return errors.Join(
		serveErr,
		httpErr,
		grpcErr,
		positionsErr,
		consumerErr,
	)
}
