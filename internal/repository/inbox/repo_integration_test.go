//go:build integration

package inbox_test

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
	"github.com/naastyurasova21/template/internal/repository/inbox"
	repotrip "github.com/naastyurasova21/template/internal/repository/trip"
)

const (
	queryTimeout  = 3 * time.Second
	deleteTripSQL = "DELETE FROM trips WHERE id = $1"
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

func newTestTrip(t *testing.T, pool *pgxpool.Pool) model.Trip {
	t.Helper()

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

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(
			context.Background(),
			5*time.Second,
		)
		defer cancel()

		if _, err := pool.Exec(ctx, deleteTripSQL, m.ID); err != nil {
			t.Errorf("cleanup trip: %v", err)
		}
	})

	return m
}

func saveTripAndCommand(
	ctx context.Context,
	pool *pgxpool.Pool,
	m model.Trip,
	commandID uuid.UUID,
) error {
	tripRepo := repotrip.New(pool, queryTimeout)
	inboxRepo := inbox.New(pool, queryTimeout)
	txManager := transaction.New(pool)

	return txManager.Do(ctx, func(txCtx context.Context) error {
		if err := inboxRepo.Lock(txCtx, commandID); err != nil {
			return err
		}

		if _, err := tripRepo.Save(txCtx, m); err != nil {
			return err
		}

		return inboxRepo.Save(txCtx, commandID, m.ID)
	})
}

func TestInbox_SaveAndExists(t *testing.T) {
	pool := setupDB(t)
	repo := inbox.New(pool, queryTimeout)
	ctx := context.Background()

	m := newTestTrip(t, pool)
	commandID := uuid.New()

	if err := saveTripAndCommand(ctx, pool, m, commandID); err != nil {
		t.Fatal(err)
	}

	exists, err := repo.Exists(ctx, commandID)
	if err != nil {
		t.Fatal(err)
	}

	if !exists {
		t.Fatal("expected processed command to exist")
	}

	var tripID uuid.UUID
	var processedAt time.Time

	err = pool.QueryRow(ctx, `
		SELECT trip_id, processed_at
		FROM processed_commands
		WHERE command_id = $1
	`, commandID).Scan(&tripID, &processedAt)
	if err != nil {
		t.Fatal(err)
	}

	if tripID != m.ID {
		t.Errorf("trip_id = %v, want %v", tripID, m.ID)
	}

	if processedAt.IsZero() {
		t.Error("processed_at must not be empty")
	}
}

func TestInbox_NotExists(t *testing.T) {
	pool := setupDB(t)
	repo := inbox.New(pool, queryTimeout)

	exists, err := repo.Exists(context.Background(), uuid.New())
	if err != nil {
		t.Fatal(err)
	}

	if exists {
		t.Error("unexpected processed command")
	}
}

func TestInbox_Duplicate(t *testing.T) {
	pool := setupDB(t)
	repo := inbox.New(pool, queryTimeout)
	txManager := transaction.New(pool)
	ctx := context.Background()

	m := newTestTrip(t, pool)
	commandID := uuid.New()

	if err := saveTripAndCommand(ctx, pool, m, commandID); err != nil {
		t.Fatal(err)
	}

	err := txManager.Do(ctx, func(txCtx context.Context) error {
		return repo.Save(txCtx, commandID, m.ID)
	})

	var pgErr *pgconn.PgError

	if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
		t.Fatalf("expected unique violation, got %v", err)
	}

	exists, err := repo.Exists(ctx, commandID)
	if err != nil {
		t.Fatal(err)
	}

	if !exists {
		t.Error("original command must remain in inbox")
	}
}

func TestInbox_TransactionRollback(t *testing.T) {
	pool := setupDB(t)
	repo := inbox.New(pool, queryTimeout)
	tripRepo := repotrip.New(pool, queryTimeout)
	txManager := transaction.New(pool)
	ctx := context.Background()

	m := newTestTrip(t, pool)
	commandID := uuid.New()
	expectedErr := errors.New("force transaction rollback")

	err := txManager.Do(ctx, func(txCtx context.Context) error {
		if err := repo.Lock(txCtx, commandID); err != nil {
			return err
		}

		if _, err := tripRepo.Save(txCtx, m); err != nil {
			return err
		}

		if err := repo.Save(txCtx, commandID, m.ID); err != nil {
			return err
		}

		exists, err := repo.Exists(txCtx, commandID)
		if err != nil {
			return err
		}

		if !exists {
			return fmt.Errorf("command missing inside transaction")
		}

		return expectedErr
	})

	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected %v, got %v", expectedErr, err)
	}

	assertRolledBack(t, pool, m.ID, commandID)
}

func assertRolledBack(
	t *testing.T,
	pool *pgxpool.Pool,
	tripID uuid.UUID,
	commandID uuid.UUID,
) {
	t.Helper()

	ctx := context.Background()

	var tripsCount, historyCount, commandsCount int

	err := pool.QueryRow(ctx, `
		SELECT
			(SELECT COUNT(*) FROM trips WHERE id = $1),
			(SELECT COUNT(*) FROM trip_status_history WHERE trip_id = $1),
			(SELECT COUNT(*) FROM processed_commands WHERE command_id = $2)
	`, tripID, commandID).Scan(
		&tripsCount,
		&historyCount,
		&commandsCount,
	)
	if err != nil {
		t.Fatal(err)
	}

	if tripsCount != 0 || historyCount != 0 || commandsCount != 0 {
		t.Errorf(
			"rollback failed: trips=%d, history=%d, commands=%d",
			tripsCount,
			historyCount,
			commandsCount,
		)
	}
}

func TestInbox_ConcurrentLock(t *testing.T) {
	pool := setupDB(t)
	repo := inbox.New(pool, queryTimeout)
	txManager := transaction.New(pool)
	ctx := context.Background()

	commandID := uuid.New()

	firstTx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}

	defer func() {
		_ = firstTx.Rollback(ctx)
	}()

	firstCtx := db.WithTx(ctx, firstTx)

	if err := repo.Lock(firstCtx, commandID); err != nil {
		t.Fatal(err)
	}

	err = txManager.Do(ctx, func(txCtx context.Context) error {
		exec := db.ExecutorFromContext(txCtx, pool)

		var acquired bool

		err := exec.QueryRow(
			txCtx,
			"SELECT pg_try_advisory_xact_lock(hashtextextended($1::text, 0))",
			commandID.String(),
		).Scan(&acquired)
		if err != nil {
			return err
		}

		if acquired {
			return fmt.Errorf("second transaction acquired the same lock")
		}

		return repo.Lock(txCtx, uuid.New())
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := firstTx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	err = txManager.Do(ctx, func(txCtx context.Context) error {
		return repo.Lock(txCtx, commandID)
	})
	if err != nil {
		t.Fatalf("lock must be available after commit: %v", err)
	}
}

func TestInbox_RequiresTransaction(t *testing.T) {
	pool := setupDB(t)
	repo := inbox.New(pool, queryTimeout)
	ctx := context.Background()

	if err := repo.Lock(ctx, uuid.New()); err == nil {
		t.Error("expected transaction requirement for Lock")
	}

	if err := repo.Save(ctx, uuid.New(), uuid.New()); err == nil {
		t.Error("expected transaction requirement for Save")
	}
}

func TestInbox_CascadeDelete(t *testing.T) {
	pool := setupDB(t)
	repo := inbox.New(pool, queryTimeout)
	ctx := context.Background()

	m := newTestTrip(t, pool)
	commandID := uuid.New()

	if err := saveTripAndCommand(ctx, pool, m, commandID); err != nil {
		t.Fatal(err)
	}

	if _, err := pool.Exec(ctx, deleteTripSQL, m.ID); err != nil {
		t.Fatal(err)
	}

	exists, err := repo.Exists(ctx, commandID)
	if err != nil {
		t.Fatal(err)
	}

	if exists {
		t.Error("processed command must be deleted with trip")
	}
}
