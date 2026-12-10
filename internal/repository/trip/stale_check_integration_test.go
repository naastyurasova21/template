//go:build integration

package trip_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	domaintrip "github.com/naastyurasova21/template/internal/domain/trip"
	"github.com/naastyurasova21/template/internal/infra/postgres/transaction"
	"github.com/naastyurasova21/template/internal/model"
	repotrip "github.com/naastyurasova21/template/internal/repository/trip"
)

func TestRepo_IsPositionStale(t *testing.T) {
	pool := setupDB(t)
	repo := repotrip.New(pool, 3*time.Second)
	txManager := transaction.New(pool)
	ctx := context.Background()

	now := time.Now().UTC().Truncate(time.Microsecond)

	createTrip := func(startedAt time.Time) model.Trip {
		t.Helper()

		trip := model.Trip{
			ID:             uuid.New(),
			UserID:         uuid.New(),
			DriverID:       uuid.New(),
			StartLatitude:  55.75,
			StartLongitude: 37.61,
			EndLatitude:    59.93,
			EndLongitude:   30.31,
			Price:          1000,
			Status:         string(domaintrip.StatusActive),
			StartedAt:      startedAt,
			CreatedAt:      now,
			UpdatedAt:      now,
		}

		cleanupTrip(t, pool, trip.ID)

		if _, err := repo.Save(ctx, trip); err != nil {
			t.Fatalf("save trip: %v", err)
		}

		return trip
	}

	savePosition := func(tripID uuid.UUID, recordedAt time.Time) {
		t.Helper()

		position := model.TripPosition{
			TripID:     tripID,
			Latitude:   59.9343,
			Longitude:  30.3351,
			RecordedAt: recordedAt,
		}

		err := txManager.Do(ctx, func(txCtx context.Context) error {
			_, err := repo.SavePosition(txCtx, position)
			return err
		})
		if err != nil {
			t.Fatalf("save position: %v", err)
		}
	}

	withoutPositions := createTrip(now.Add(-15 * time.Minute))

	oldPosition := createTrip(now.Add(-20 * time.Minute))
	savePosition(oldPosition.ID, now.Add(-10*time.Minute))

	freshPosition := createTrip(now.Add(-20 * time.Minute))
	savePosition(freshPosition.ID, now.Add(-time.Minute))

	completed := createTrip(now.Add(-20 * time.Minute))
	savePosition(completed.ID, now.Add(-10*time.Minute))

	finishedAt := now
	completed.Status = string(domaintrip.StatusCompleted)
	completed.FinishedAt = &finishedAt
	completed.UpdatedAt = finishedAt

	err := txManager.Do(ctx, func(txCtx context.Context) error {
		_, err := repo.Update(txCtx, completed)
		return err
	})
	if err != nil {
		t.Fatalf("finish trip: %v", err)
	}

	tests := []struct {
		name   string
		tripID uuid.UUID
		want   bool
	}{
		{
			name:   "old trip without positions",
			tripID: withoutPositions.ID,
			want:   true,
		},
		{
			name:   "old position",
			tripID: oldPosition.ID,
			want:   true,
		},
		{
			name:   "fresh position",
			tripID: freshPosition.ID,
			want:   false,
		},
		{
			name:   "completed trip",
			tripID: completed.ID,
			want:   false,
		},
		{
			name:   "nonexistent trip",
			tripID: uuid.New(),
			want:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := repo.IsPositionStale(ctx, tt.tripID, 5*time.Minute)
			if err != nil {
				t.Fatalf("IsPositionStale: %v", err)
			}

			if got != tt.want {
				t.Errorf("stale = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestRepo_IsPositionStaleInvalidDuration(t *testing.T) {
	repo := repotrip.New(nil, 3*time.Second)

	for _, duration := range []time.Duration{0, -time.Minute} {
		_, err := repo.IsPositionStale(context.Background(), uuid.New(), duration)
		if err == nil {
			t.Errorf("duration %v: expected error", duration)
		}
	}
}

func TestRepo_IsPositionStaleCanceledContext(t *testing.T) {
	pool := setupDB(t)
	repo := repotrip.New(pool, 3*time.Second)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := repo.IsPositionStale(ctx, uuid.New(), 5*time.Minute)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v, want context.Canceled", err)
	}
}
