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
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"

	"github.com/naastyurasova21/template/internal/config"
	"github.com/naastyurasova21/template/internal/db"
	domaintrip "github.com/naastyurasova21/template/internal/domain/trip"
	"github.com/naastyurasova21/template/internal/infra/postgres/transaction"
	"github.com/naastyurasova21/template/internal/model"
	repotrip "github.com/naastyurasova21/template/internal/repository/trip"
)

func setupDB(t *testing.T) *pgxpool.Pool {
	t.Helper()

	if err := godotenv.Load("../../../.env"); err != nil {
		t.Logf("warning: could not load .env: %v", err)
	}

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("load config: %v", err)
	}

	pool, err := db.NewPool(context.Background(), cfg)
	if err != nil {
		t.Fatalf("connect to db: %v", err)
	}

	t.Cleanup(pool.Close)
	return pool
}

func cleanupTrip(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) {
	t.Helper()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		if _, err := pool.Exec(ctx, "DELETE FROM trips WHERE id = $1", id); err != nil {
			t.Errorf("cleanup trip %s: %v", id, err)
		}
	})
}

func TestRepo_SaveAndGet(t *testing.T) {
	pool := setupDB(t)
	repo := repotrip.New(pool, 3*time.Second)
	txManager := transaction.New(pool)
	ctx := context.Background()

	now := time.Now().UTC()
	m := model.Trip{
		ID:             uuid.New(),
		UserID:         uuid.New(),
		DriverID:       uuid.New(),
		StartLatitude:  55.75,
		StartLongitude: 37.61,
		EndLatitude:    59.93,
		EndLongitude:   30.31,
		Price:          1450,
		Status:         string(domaintrip.StatusActive),
		StartedAt:      now,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	cleanupTrip(t, pool, m.ID)

	saved, err := repo.Save(ctx, m)
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if saved.ID != m.ID {
		t.Errorf("saved.ID = %v, want %v", saved.ID, m.ID)
	}

	fetched, err := repo.GetByID(ctx, m.ID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if fetched.Status != string(domaintrip.StatusActive) {
		t.Errorf("status = %q, want %q", fetched.Status, domaintrip.StatusActive)
	}

	finishedAt := time.Now().UTC()
	domainTrip := &domaintrip.Trip{
		ID:         fetched.ID,
		Status:     domaintrip.Status(fetched.Status),
		StartedAt:  fetched.StartedAt,
		FinishedAt: fetched.FinishedAt,
	}
	if err := domainTrip.Finish(finishedAt); err != nil {
		t.Fatalf("domain Finish: %v", err)
	}

	updated := *fetched
	updated.Status = string(domainTrip.Status)
	updated.FinishedAt = domainTrip.FinishedAt
	updated.UpdatedAt = finishedAt

	var finished *model.Trip
	if err := txManager.Do(ctx, func(txCtx context.Context) error {
		var updateErr error
		finished, updateErr = repo.Update(txCtx, updated)
		return updateErr
	}); err != nil {
		t.Fatalf("transactional Update: %v", err)
	}

	if finished.Status != string(domaintrip.StatusCompleted) {
		t.Errorf("status = %q, want %q", finished.Status, domaintrip.StatusCompleted)
	}
	if finished.FinishedAt == nil {
		t.Fatal("finished_at must not be nil")
	}

	var historyCount int
	if err := pool.QueryRow(ctx,
		"SELECT COUNT(*) FROM trip_status_history WHERE trip_id = $1",
		m.ID,
	).Scan(&historyCount); err != nil {
		t.Fatalf("count history: %v", err)
	}
	if historyCount != 2 {
		t.Errorf("history count = %d, want 2 (created and completed)", historyCount)
	}
}

func TestRepo_TransactionRollback(t *testing.T) {
	pool := setupDB(t)
	repo := repotrip.New(pool, 3*time.Second)
	txManager := transaction.New(pool)
	ctx := context.Background()

	now := time.Now().UTC()
	m := model.Trip{
		ID:             uuid.New(),
		UserID:         uuid.New(),
		DriverID:       uuid.New(),
		StartLatitude:  55.75,
		StartLongitude: 37.61,
		EndLatitude:    59.93,
		EndLongitude:   30.31,
		Price:          100,
		Status:         string(domaintrip.StatusActive),
		StartedAt:      now,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	cleanupTrip(t, pool, m.ID)

	err := txManager.Do(ctx, func(txCtx context.Context) error {
		if _, err := repo.Save(txCtx, m); err != nil {
			return err
		}

		exec := db.ExecutorFromContext(txCtx, pool)
		var tripsCount, historyCount int
		if err := exec.QueryRow(txCtx,
			"SELECT COUNT(*) FROM trips WHERE id = $1", m.ID,
		).Scan(&tripsCount); err != nil {
			return err
		}
		if err := exec.QueryRow(txCtx,
			"SELECT COUNT(*) FROM trip_status_history WHERE trip_id = $1", m.ID,
		).Scan(&historyCount); err != nil {
			return err
		}
		if tripsCount != 1 || historyCount != 1 {
			return fmt.Errorf("inside transaction: trips=%d, history=%d; want 1, 1", tripsCount, historyCount)
		}

		_, err := exec.Exec(txCtx, `
			INSERT INTO trip_status_history (trip_id, to_status, changed_at)
			VALUES ($1, $2, $3)
		`, m.ID, "invalid", now)
		return err
	})
	if err == nil {
		t.Fatal("expected constraint error, got nil")
	}
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23514" {
		t.Fatalf("expected PostgreSQL CHECK violation (23514), got %v", err)
	}

	var tripsCount, historyCount int
	if err := pool.QueryRow(ctx,
		"SELECT COUNT(*) FROM trips WHERE id = $1", m.ID,
	).Scan(&tripsCount); err != nil {
		t.Fatalf("count trips after rollback: %v", err)
	}
	if err := pool.QueryRow(ctx,
		"SELECT COUNT(*) FROM trip_status_history WHERE trip_id = $1", m.ID,
	).Scan(&historyCount); err != nil {
		t.Fatalf("count history after rollback: %v", err)
	}
	if tripsCount != 0 {
		t.Errorf("trips count = %d, want 0 after rollback", tripsCount)
	}
	if historyCount != 0 {
		t.Errorf("history count = %d, want 0 after rollback", historyCount)
	}
}

func TestRepo_DriverBusy(t *testing.T) {
	pool := setupDB(t)
	repo := repotrip.New(pool, 3*time.Second)
	ctx := context.Background()

	now := time.Now().UTC()
	driverID := uuid.New()

	first := model.Trip{
		ID:             uuid.New(),
		UserID:         uuid.New(),
		DriverID:       driverID,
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

	second := first
	second.ID = uuid.New()
	second.UserID = uuid.New()

	cleanupTrip(t, pool, first.ID)
	cleanupTrip(t, pool, second.ID)

	if _, err := repo.Save(ctx, first); err != nil {
		t.Fatalf("save first trip: %v", err)
	}
	_, err := repo.Save(ctx, second)
	if !errors.Is(err, domaintrip.ErrDriverBusy) {
		t.Fatalf("save second trip: err = %v, want ErrDriverBusy", err)
	}

	var count int
	if err := pool.QueryRow(ctx,
		"SELECT COUNT(*) FROM trips WHERE driver_id = $1 AND status = 'active'",
		driverID,
	).Scan(&count); err != nil {
		t.Fatalf("count active trips: %v", err)
	}

	if count != 1 {
		t.Errorf("active trips = %d, want 1", count)
	}

	var tripsCount, historyCount int

	if err := pool.QueryRow(ctx,
		"SELECT COUNT(*) FROM trips WHERE id = $1",
		second.ID,
	).Scan(&tripsCount); err != nil {
		t.Fatalf("count second trip: %v", err)
	}

	if err := pool.QueryRow(ctx,
		"SELECT COUNT(*) FROM trip_status_history WHERE trip_id = $1",
		second.ID,
	).Scan(&historyCount); err != nil {
		t.Fatalf("count second history: %v", err)
	}

	if tripsCount != 0 || historyCount != 0 {
		t.Errorf(
			"second trip persisted: trips=%d, history=%d; want 0, 0",
			tripsCount,
			historyCount,
		)
	}
}
