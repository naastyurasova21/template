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

func TestRepo_FindStaleTrips(t *testing.T) {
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

	found, err := repo.FindStaleTrips(ctx, 5*time.Minute)
	if err != nil {
		t.Fatalf("FindStaleTrips: %v", err)
	}

	testTrips := map[uuid.UUID]bool{
		withoutPositions.ID: false,
		oldPosition.ID:      false,
		freshPosition.ID:    false,
		completed.ID:        false,
	}

	var matching []model.StaleTrip

	for _, trip := range found {
		if _, ok := testTrips[trip.TripID]; !ok {
			continue
		}

		testTrips[trip.TripID] = true
		matching = append(matching, trip)
	}

	if !testTrips[withoutPositions.ID] {
		t.Error("active trip without positions must be stale")
	}

	if !testTrips[oldPosition.ID] {
		t.Error("active trip with old position must be stale")
	}

	if testTrips[freshPosition.ID] {
		t.Error("active trip with fresh position must not be stale")
	}

	if testTrips[completed.ID] {
		t.Error("completed trip must not be stale")
	}

	if len(matching) != 2 {
		t.Fatalf("matching stale trips = %d, want 2", len(matching))
	}

	if matching[0].TripID != withoutPositions.ID {
		t.Errorf("first stale trip = %v, want %v", matching[0].TripID, withoutPositions.ID)
	}

	if matching[1].TripID != oldPosition.ID {
		t.Errorf("second stale trip = %v, want %v", matching[1].TripID, oldPosition.ID)
	}

	if matching[0].DriverID != withoutPositions.DriverID {
		t.Errorf("driver ID = %v, want %v", matching[0].DriverID, withoutPositions.DriverID)
	}

	if !matching[0].LastActivity.Equal(withoutPositions.StartedAt) {
		t.Errorf("last activity = %v, want %v", matching[0].LastActivity, withoutPositions.StartedAt)
	}

	if !matching[1].LastActivity.Equal(now.Add(-10 * time.Minute)) {
		t.Errorf("last activity = %v, want old position time", matching[1].LastActivity)
	}
}

func TestRepo_FindStaleTripsInvalidDuration(t *testing.T) {
	repo := repotrip.New(nil, 3*time.Second)

	for _, duration := range []time.Duration{0, -time.Minute} {
		_, err := repo.FindStaleTrips(context.Background(), duration)
		if err == nil {
			t.Errorf("duration %v: expected error", duration)
		}
	}
}

func TestRepo_FindStaleTripsCanceledContext(t *testing.T) {
	pool := setupDB(t)
	repo := repotrip.New(pool, 3*time.Second)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := repo.FindStaleTrips(ctx, 5*time.Minute)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v, want context.Canceled", err)
	}
}
