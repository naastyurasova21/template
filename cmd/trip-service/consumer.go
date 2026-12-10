package main

import (
	"context"
	"log/slog"
	"time"
)

const consumerRetryInterval = 2 * time.Second

func runConsumer(
	ctx context.Context,
	run func(context.Context) error,
	logger *slog.Logger,
	retryInterval time.Duration,
) error {
	for {
		if ctx.Err() != nil {
			return nil
		}

		err := run(ctx)

		if ctx.Err() != nil {
			return err
		}

		logger.WarnContext(
			ctx,
			"kafka consumer disconnected, retrying",
			"err", err,
			"retry_interval", retryInterval,
		)

		timer := time.NewTimer(retryInterval)

		select {
		case <-ctx.Done():
			timer.Stop()

			return nil
		case <-timer.C:
		}
	}
}
