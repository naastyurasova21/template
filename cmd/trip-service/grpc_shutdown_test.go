package main

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	healthv1 "google.golang.org/grpc/health/grpc_health_v1"
)

type blockingHealthServer struct {
	healthv1.UnimplementedHealthServer
	started chan struct{}
}

func (s *blockingHealthServer) Check(
	ctx context.Context,
	_ *healthv1.HealthCheckRequest,
) (*healthv1.HealthCheckResponse, error) {
	close(s.started)
	<-ctx.Done()

	return nil, ctx.Err()
}

func TestStopGRPC_Success(t *testing.T) {
	server := grpc.NewServer()

	ctx, cancel := context.WithTimeout(
		context.Background(),
		time.Second,
	)
	defer cancel()

	if err := stopGRPC(ctx, server); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestStopGRPC_Timeout(t *testing.T) {
	server := grpc.NewServer()
	service := &blockingHealthServer{
		started: make(chan struct{}),
	}

	healthv1.RegisterHealthServer(server, service)

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		server.Stop()
		_ = listener.Close()
	})

	go func() {
		_ = server.Serve(listener)
	}()

	conn, err := grpc.NewClient(
		listener.Addr().String(),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	requestCtx, requestCancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)
	defer requestCancel()

	requestDone := make(chan struct{})

	go func() {
		defer close(requestDone)

		client := healthv1.NewHealthClient(conn)

		_, _ = client.Check(
			requestCtx,
			&healthv1.HealthCheckRequest{},
		)
	}()

	select {
	case <-service.started:
	case <-requestCtx.Done():
		t.Fatal("request did not start")
	}

	shutdownCtx, shutdownCancel := context.WithTimeout(
		context.Background(),
		50*time.Millisecond,
	)
	defer shutdownCancel()

	err = stopGRPC(shutdownCtx, server)

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected deadline exceeded, got %v", err)
	}

	select {
	case <-requestDone:
	case <-time.After(time.Second):
		t.Fatal("request did not stop")
	}
}
