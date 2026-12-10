package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"
)

func TestRunConsumer_RetryAfterError(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	attempts := 0

	run := func(_ context.Context) error {
		attempts++

		if attempts == 1 {
			return errors.New("broker unavailable")
		}

		cancel()

		return nil
	}

	err := runConsumer(
		ctx,
		run,
		logger,
		time.Millisecond,
	)
	if err != nil {
		t.Fatal(err)
	}

	if attempts != 2 {
		t.Fatalf("attempts = %d, want 2", attempts)
	}
}

func TestRunConsumer_RetryAfterUnexpectedStop(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	attempts := 0

	run := func(_ context.Context) error {
		attempts++

		if attempts == 2 {
			cancel()
		}

		return nil
	}

	err := runConsumer(
		ctx,
		run,
		logger,
		time.Millisecond,
	)
	if err != nil {
		t.Fatal(err)
	}

	if attempts != 2 {
		t.Fatalf("attempts = %d, want 2", attempts)
	}
}

func TestRunConsumer_Cancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	run := func(_ context.Context) error {
		t.Fatal("consumer must not start")

		return nil
	}

	if err := runConsumer(ctx, run, logger, time.Millisecond); err != nil {
		t.Fatal(err)
	}
}

func TestRunConsumer_CancelDuringRetry(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	started := make(chan struct{})
	done := make(chan error, 1)

	run := func(_ context.Context) error {
		close(started)

		return errors.New("connection failed")
	}

	go func() {
		done <- runConsumer(ctx, run, logger, time.Hour)
	}()

	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("consumer did not start")
	}

	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("consumer did not stop")
	}
}

func TestRunConsumer_ShutdownError(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	expectedErr := errors.New("consumer close failed")

	run := func(_ context.Context) error {
		cancel()

		return expectedErr
	}

	err := runConsumer(ctx, run, logger, time.Millisecond)

	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected %v, got %v", expectedErr, err)
	}
}
