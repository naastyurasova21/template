package main

import (
	"context"

	"google.golang.org/grpc"
)

func stopGRPC(ctx context.Context, server *grpc.Server) error {
	done := make(chan struct{})

	go func() {
		server.GracefulStop()
		close(done)
	}()

	select {
	case <-done:
		return nil
	case <-ctx.Done():
		server.Stop()
		<-done
		return ctx.Err()
	}
}
