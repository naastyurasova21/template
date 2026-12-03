package main

import (
	"context"
	"errors"
	"fmt"
	"time"
)

type outstandingQueue interface {
	Outstanding() int
}

func stopPositions(
	ctx context.Context,
	stopScanner context.CancelFunc,
	scannerDone <-chan struct{},
	queue outstandingQueue,
	stopWorkers context.CancelFunc,
	workersDone <-chan struct{},
) error {
	stopScanner()

	select {
	case <-scannerDone:
	case <-ctx.Done():
		stopWorkers()
		return fmt.Errorf("stop position scanner: %w", ctx.Err())
	}

	drainCtx := ctx

	if deadline, ok := ctx.Deadline(); ok {
		remaining := time.Until(deadline)

		if remaining > 0 {
			reserve := remaining / 4
			if reserve > time.Second {
				reserve = time.Second
			}

			var cancelDrain context.CancelFunc
			drainCtx, cancelDrain = context.WithDeadline(ctx, deadline.Add(-reserve))
			defer cancelDrain()
		}
	}

	drainErr := waitForQueue(drainCtx, queue)

	stopWorkers()

	select {
	case <-workersDone:
	case <-ctx.Done():
		return errors.Join(
			drainErr,
			fmt.Errorf("stop position workers: %w", ctx.Err()),
		)
	}

	return drainErr
}

func waitForQueue(ctx context.Context, queue outstandingQueue) error {
	ticker := time.NewTicker(25 * time.Millisecond)
	defer ticker.Stop()

	for {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("drain position queue: %w", err)
		}

		if queue.Outstanding() == 0 {
			return nil
		}

		select {
		case <-ctx.Done():
			return fmt.Errorf("drain position queue: %w", ctx.Err())
		case <-ticker.C:
		}
	}
}
