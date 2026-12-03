//go:build integration

package trip_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	domaintrip "github.com/naastyurasova21/template/internal/domain/trip"
	"github.com/naastyurasova21/template/internal/infra/postgres/transaction"
	"github.com/naastyurasova21/template/internal/model"
	repotrip "github.com/naastyurasova21/template/internal/repository/trip"
)

func TestRepo_SavePosition(t *testing.T) {
	pool := setupDB(t)
	repo := repotrip.New(pool, 3*time.Second)
	txManager := transaction.New(pool)
	ctx := context.Background()

	now := time.Now().UTC().Truncate(time.Microsecond)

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
		StartedAt:      now,
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	cleanupTrip(t, pool, trip.ID)

	if _, err := repo.Save(ctx, trip); err != nil {
		t.Fatalf("save trip: %v", err)
	}

	position := model.TripPosition{
		TripID:     trip.ID,
		Latitude:   59.9343,
		Longitude:  30.3351,
		RecordedAt: now,
	}

	var saved *model.TripPosition

	err := txManager.Do(ctx, func(txCtx context.Context) error {
		var saveErr error
		saved, saveErr = repo.SavePosition(txCtx, position)
		return saveErr
	})
	if err != nil {
		t.Fatalf("save position: %v", err)
	}

	if saved.ID == 0 {
		t.Fatal("expected generated position ID")
	}

	var count int
	err = pool.QueryRow(ctx,
		"SELECT COUNT(*) FROM trip_positions WHERE trip_id = $1",
		trip.ID,
	).Scan(&count)
	if err != nil {
		t.Fatalf("count positions: %v", err)
	}

	if count != 1 {
		t.Errorf("positions count = %d, want 1", count)
	}

	var lastPositionAt time.Time
	err = pool.QueryRow(ctx,
		"SELECT last_position_at FROM trips WHERE id = $1",
		trip.ID,
	).Scan(&lastPositionAt)
	if err != nil {
		t.Fatalf("get last_position_at: %v", err)
	}

	if !lastPositionAt.Equal(now) {
		t.Errorf("last_position_at = %v, want %v", lastPositionAt, now)
	}
}

func TestRepo_SavePositionOutOfOrder(t *testing.T) {
	pool := setupDB(t)
	repo := repotrip.New(pool, 3*time.Second)
	txManager := transaction.New(pool)
	ctx := context.Background()

	now := time.Now().UTC().Truncate(time.Microsecond)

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
		StartedAt:      now,
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	cleanupTrip(t, pool, trip.ID)

	if _, err := repo.Save(ctx, trip); err != nil {
		t.Fatalf("save trip: %v", err)
	}

	newerTime := now.Add(-5 * time.Minute)
	olderTime := now.Add(-10 * time.Minute)

	for _, recordedAt := range []time.Time{newerTime, olderTime} {
		position := model.TripPosition{
			TripID:     trip.ID,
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

	var count int
	err := pool.QueryRow(ctx,
		"SELECT COUNT(*) FROM trip_positions WHERE trip_id = $1",
		trip.ID,
	).Scan(&count)
	if err != nil {
		t.Fatalf("count positions: %v", err)
	}

	if count != 2 {
		t.Errorf("positions count = %d, want 2", count)
	}

	var lastPositionAt time.Time
	err = pool.QueryRow(ctx,
		"SELECT last_position_at FROM trips WHERE id = $1",
		trip.ID,
	).Scan(&lastPositionAt)
	if err != nil {
		t.Fatalf("get last_position_at: %v", err)
	}

	if !lastPositionAt.Equal(newerTime) {
		t.Errorf("last_position_at = %v, want %v", lastPositionAt, newerTime)
	}
}

func TestRepo_SavePositionCompletedTrip(t *testing.T) {
	pool := setupDB(t)
	repo := repotrip.New(pool, 3*time.Second)
	txManager := transaction.New(pool)
	ctx := context.Background()

	now := time.Now().UTC().Truncate(time.Microsecond)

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
		StartedAt:      now,
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	cleanupTrip(t, pool, trip.ID)

	if _, err := repo.Save(ctx, trip); err != nil {
		t.Fatalf("save trip: %v", err)
	}

	finishedAt := now.Add(time.Second)
	completed := trip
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

	position := model.TripPosition{
		TripID:     trip.ID,
		Latitude:   59.9343,
		Longitude:  30.3351,
		RecordedAt: now,
	}

	err = txManager.Do(ctx, func(txCtx context.Context) error {
		_, err := repo.SavePosition(txCtx, position)
		return err
	})

	if !errors.Is(err, domaintrip.ErrTripCompleted) {
		t.Fatalf("SavePosition error = %v, want ErrTripCompleted", err)
	}

	var count int
	err = pool.QueryRow(ctx,
		"SELECT COUNT(*) FROM trip_positions WHERE trip_id = $1",
		trip.ID,
	).Scan(&count)
	if err != nil {
		t.Fatalf("count positions: %v", err)
	}

	if count != 0 {
		t.Errorf("positions count = %d, want 0", count)
	}

	var lastPositionAt *time.Time
	err = pool.QueryRow(ctx,
		"SELECT last_position_at FROM trips WHERE id = $1",
		trip.ID,
	).Scan(&lastPositionAt)
	if err != nil {
		t.Fatalf("get last_position_at: %v", err)
	}

	if lastPositionAt != nil {
		t.Errorf("last_position_at = %v, want nil", lastPositionAt)
	}
}

func TestRepo_SavePositionRollback(t *testing.T) {
	pool := setupDB(t)
	repo := repotrip.New(pool, 3*time.Second)
	txManager := transaction.New(pool)
	ctx := context.Background()

	now := time.Now().UTC().Truncate(time.Microsecond)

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
		StartedAt:      now,
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	cleanupTrip(t, pool, trip.ID)

	if _, err := repo.Save(ctx, trip); err != nil {
		t.Fatalf("save trip: %v", err)
	}

	position := model.TripPosition{
		TripID:     trip.ID,
		Latitude:   59.9343,
		Longitude:  30.3351,
		RecordedAt: now,
	}

	expectedErr := errors.New("rollback test")

	err := txManager.Do(ctx, func(txCtx context.Context) error {
		if _, err := repo.SavePosition(txCtx, position); err != nil {
			return err
		}

		return expectedErr
	})

	if !errors.Is(err, expectedErr) {
		t.Fatalf("transaction error = %v, want %v", err, expectedErr)
	}

	var count int
	err = pool.QueryRow(ctx,
		"SELECT COUNT(*) FROM trip_positions WHERE trip_id = $1",
		trip.ID,
	).Scan(&count)
	if err != nil {
		t.Fatalf("count positions: %v", err)
	}

	if count != 0 {
		t.Errorf("positions count = %d, want 0", count)
	}

	var lastPositionAt *time.Time
	err = pool.QueryRow(ctx,
		"SELECT last_position_at FROM trips WHERE id = $1",
		trip.ID,
	).Scan(&lastPositionAt)
	if err != nil {
		t.Fatalf("get last_position_at: %v", err)
	}

	if lastPositionAt != nil {
		t.Errorf("last_position_at = %v, want nil", lastPositionAt)
	}
}

func TestRepo_SavePositionSQLRollback(t *testing.T) {
	pool := setupDB(t)
	repo := repotrip.New(pool, 3*time.Second)
	txManager := transaction.New(pool)
	ctx := context.Background()

	now := time.Now().UTC().Truncate(time.Microsecond)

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
		StartedAt:      now,
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	cleanupTrip(t, pool, trip.ID)

	if _, err := repo.Save(ctx, trip); err != nil {
		t.Fatalf("save trip: %v", err)
	}

	position := model.TripPosition{
		TripID:     trip.ID,
		Latitude:   100,
		Longitude:  30.3351,
		RecordedAt: now,
	}

	err := txManager.Do(ctx, func(txCtx context.Context) error {
		_, err := repo.SavePosition(txCtx, position)
		return err
	})

	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23514" {
		t.Fatalf("expected CHECK violation 23514, got %v", err)
	}

	var count int
	err = pool.QueryRow(ctx,
		"SELECT COUNT(*) FROM trip_positions WHERE trip_id = $1",
		trip.ID,
	).Scan(&count)
	if err != nil {
		t.Fatalf("count positions: %v", err)
	}

	if count != 0 {
		t.Errorf("positions count = %d, want 0", count)
	}

	var lastPositionAt *time.Time
	err = pool.QueryRow(ctx,
		"SELECT last_position_at FROM trips WHERE id = $1",
		trip.ID,
	).Scan(&lastPositionAt)
	if err != nil {
		t.Fatalf("get last_position_at: %v", err)
	}

	if lastPositionAt != nil {
		t.Errorf("last_position_at = %v, want nil", lastPositionAt)
	}
}

func TestRepo_SavePositionConcurrentWithFinish(t *testing.T) {
	pool := setupDB(t)
	repo := repotrip.New(pool, 3*time.Second)
	txManager := transaction.New(pool)
	ctx := context.Background()

	for i := 0; i < 10; i++ {
		t.Run(fmt.Sprintf("attempt_%d", i), func(t *testing.T) {
			now := time.Now().UTC().Truncate(time.Microsecond)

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
				StartedAt:      now,
				CreatedAt:      now,
				UpdatedAt:      now,
			}

			cleanupTrip(t, pool, trip.ID)

			if _, err := repo.Save(ctx, trip); err != nil {
				t.Fatalf("save trip: %v", err)
			}

			position := model.TripPosition{
				TripID:     trip.ID,
				Latitude:   59.9343,
				Longitude:  30.3351,
				RecordedAt: now,
			}

			finishedAt := now.Add(time.Second)
			completed := trip
			completed.Status = string(domaintrip.StatusCompleted)
			completed.FinishedAt = &finishedAt
			completed.UpdatedAt = finishedAt

			start := make(chan struct{})
			ready := make(chan struct{}, 2)
			saveResult := make(chan error, 1)
			finishResult := make(chan error, 1)

			go func() {
				ready <- struct{}{}
				<-start

				err := txManager.Do(ctx, func(txCtx context.Context) error {
					_, err := repo.SavePosition(txCtx, position)
					return err
				})

				saveResult <- err
			}()

			go func() {
				ready <- struct{}{}
				<-start

				err := txManager.Do(ctx, func(txCtx context.Context) error {
					_, err := repo.Update(txCtx, completed)
					return err
				})

				finishResult <- err
			}()

			<-ready
			<-ready
			close(start)

			saveErr := <-saveResult
			finishErr := <-finishResult

			if finishErr != nil {
				t.Fatalf("finish trip: %v", finishErr)
			}

			if saveErr != nil && !errors.Is(saveErr, domaintrip.ErrTripCompleted) {
				t.Fatalf("save position: unexpected error %v", saveErr)
			}

			var status string
			var lastPositionAt *time.Time

			err := pool.QueryRow(ctx,
				"SELECT status, last_position_at FROM trips WHERE id = $1",
				trip.ID,
			).Scan(&status, &lastPositionAt)
			if err != nil {
				t.Fatalf("get trip state: %v", err)
			}

			if status != string(domaintrip.StatusCompleted) {
				t.Errorf("status = %q, want completed", status)
			}

			var count int
			err = pool.QueryRow(ctx,
				"SELECT COUNT(*) FROM trip_positions WHERE trip_id = $1",
				trip.ID,
			).Scan(&count)
			if err != nil {
				t.Fatalf("count positions: %v", err)
			}

			if saveErr == nil {
				if count != 1 {
					t.Errorf("positions count = %d, want 1", count)
				}

				if lastPositionAt == nil || !lastPositionAt.Equal(now) {
					t.Errorf("last_position_at = %v, want %v", lastPositionAt, now)
				}
			} else {
				if count != 0 {
					t.Errorf("positions count = %d, want 0", count)
				}

				if lastPositionAt != nil {
					t.Errorf("last_position_at = %v, want nil", lastPositionAt)
				}
			}
		})
	}
}

func TestRepo_ListPositionsOrder(t *testing.T) {
	pool := setupDB(t)
	repo := repotrip.New(pool, 3*time.Second)
	txManager := transaction.New(pool)
	ctx := context.Background()

	now := time.Now().UTC().Truncate(time.Microsecond)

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
		StartedAt:      now,
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	cleanupTrip(t, pool, trip.ID)

	if _, err := repo.Save(ctx, trip); err != nil {
		t.Fatalf("save trip: %v", err)
	}

	times := []time.Time{
		now.Add(-5 * time.Minute),
		now.Add(-10 * time.Minute),
		now.Add(-5 * time.Minute),
	}

	for _, recordedAt := range times {
		position := model.TripPosition{
			TripID:     trip.ID,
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

	positions, err := repo.ListPositions(ctx, trip.ID)
	if err != nil {
		t.Fatalf("ListPositions: %v", err)
	}

	if len(positions) != 3 {
		t.Fatalf("positions count = %d, want 3", len(positions))
	}

	expectedTimes := []time.Time{
		now.Add(-10 * time.Minute),
		now.Add(-5 * time.Minute),
		now.Add(-5 * time.Minute),
	}

	for i, position := range positions {
		if !position.RecordedAt.Equal(expectedTimes[i]) {
			t.Errorf("position %d recorded_at = %v, want %v", i, position.RecordedAt, expectedTimes[i])
		}
	}

	if positions[1].ID >= positions[2].ID {
		t.Errorf("positions with equal recorded_at must be sorted by ascending ID")
	}
}

func TestRepo_ListPositionsEmpty(t *testing.T) {
	pool := setupDB(t)
	repo := repotrip.New(pool, 3*time.Second)
	ctx := context.Background()

	now := time.Now().UTC()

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
		StartedAt:      now,
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	cleanupTrip(t, pool, trip.ID)

	if _, err := repo.Save(ctx, trip); err != nil {
		t.Fatalf("save trip: %v", err)
	}

	positions, err := repo.ListPositions(ctx, trip.ID)
	if err != nil {
		t.Fatalf("ListPositions: %v", err)
	}

	if positions == nil {
		t.Fatal("expected empty slice, got nil")
	}

	if len(positions) != 0 {
		t.Errorf("positions count = %d, want 0", len(positions))
	}
}

func TestRepo_ListPositionsNotFound(t *testing.T) {
	pool := setupDB(t)
	repo := repotrip.New(pool, 3*time.Second)
	ctx := context.Background()

	positions, err := repo.ListPositions(ctx, uuid.New())

	if !errors.Is(err, domaintrip.ErrTripNotFound) {
		t.Fatalf("error = %v, want ErrTripNotFound", err)
	}

	if positions != nil {
		t.Errorf("positions = %v, want nil", positions)
	}
}

func TestRepo_ListPositionsCompletedTrip(t *testing.T) {
	pool := setupDB(t)
	repo := repotrip.New(pool, 3*time.Second)
	txManager := transaction.New(pool)
	ctx := context.Background()

	now := time.Now().UTC().Truncate(time.Microsecond)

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
		StartedAt:      now,
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	cleanupTrip(t, pool, trip.ID)

	if _, err := repo.Save(ctx, trip); err != nil {
		t.Fatalf("save trip: %v", err)
	}

	position := model.TripPosition{
		TripID:     trip.ID,
		Latitude:   59.9343,
		Longitude:  30.3351,
		RecordedAt: now,
	}

	err := txManager.Do(ctx, func(txCtx context.Context) error {
		_, err := repo.SavePosition(txCtx, position)
		return err
	})
	if err != nil {
		t.Fatalf("save position: %v", err)
	}

	finishedAt := now.Add(time.Second)
	completed := trip
	completed.Status = string(domaintrip.StatusCompleted)
	completed.FinishedAt = &finishedAt
	completed.UpdatedAt = finishedAt

	err = txManager.Do(ctx, func(txCtx context.Context) error {
		_, err := repo.Update(txCtx, completed)
		return err
	})
	if err != nil {
		t.Fatalf("finish trip: %v", err)
	}

	positions, err := repo.ListPositions(ctx, trip.ID)
	if err != nil {
		t.Fatalf("ListPositions: %v", err)
	}

	if len(positions) != 1 {
		t.Fatalf("positions count = %d, want 1", len(positions))
	}

	if !positions[0].RecordedAt.Equal(now) {
		t.Errorf("recorded_at = %v, want %v", positions[0].RecordedAt, now)
	}
}
