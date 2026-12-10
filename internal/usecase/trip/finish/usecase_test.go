package finish_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.uber.org/mock/gomock"

	"github.com/naastyurasova21/template/internal/domain/trip"
	"github.com/naastyurasova21/template/internal/model"
	"github.com/naastyurasova21/template/internal/model/events"
	"github.com/naastyurasova21/template/internal/usecase/trip/finish"
)

func TestExecute_Success(t *testing.T) {
	tests := []struct {
		name       string
		publishErr error
	}{
		{
			name: "event published",
		},
		{
			name:       "publication failed",
			publishErr: errors.New("broker unavailable"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)

			mockRepo := NewMockTripRepository(ctrl)
			mockTx := NewMockTxManager(ctrl)
			mockMetrics := NewMockMetrics(ctrl)
			mockPublisher := NewMockEventPublisher(ctrl)
			mockLogger := NewMockLogger(ctrl)

			uc := finish.New(
				mockRepo,
				mockTx,
				mockMetrics,
				mockLogger,
				mockPublisher,
			)

			id := uuid.New()
			finishedAt := time.Now().UTC()
			committed := false

			mockRepo.EXPECT().
				GetByID(gomock.Any(), id).
				Return(&model.Trip{
					ID:     id,
					Status: string(trip.StatusActive),
				}, nil)

			mockTx.EXPECT().
				Do(gomock.Any(), gomock.Any()).
				DoAndReturn(
					func(ctx context.Context, fn func(context.Context) error) error {
						if err := fn(ctx); err != nil {
							return err
						}

						committed = true

						return nil
					},
				)

			expected := &model.Trip{
				ID:         id,
				UserID:     uuid.New(),
				DriverID:   uuid.New(),
				Status:     string(trip.StatusCompleted),
				Price:      1500,
				StartedAt:  finishedAt.Add(-time.Hour),
				FinishedAt: &finishedAt,
			}

			mockRepo.EXPECT().
				Update(gomock.Any(), gomock.Any()).
				Return(expected, nil)

			mockMetrics.EXPECT().IncCompleted(gomock.Any())

			mockLogger.EXPECT().
				InfoContext(gomock.Any(), "trip completed", gomock.Any(), gomock.Any())

			mockPublisher.EXPECT().
				PublishTripCompleted(gomock.Any(), gomock.Any()).
				DoAndReturn(
					func(ctx context.Context, event events.TripCompletedEvent) error {
						if !committed {
							t.Error("event published before transaction commit")
						}

						if event.TripID != expected.ID ||
							event.UserID != expected.UserID ||
							event.DriverID != expected.DriverID ||
							event.Price != expected.Price {
							t.Error("unexpected event data")
						}

						if event.EventID == uuid.Nil {
							t.Error("expected non-empty event ID")
						}

						if event.EventType != events.TripCompletedEventType {
							t.Error("unexpected event type")
						}

						if _, ok := ctx.Deadline(); !ok {
							t.Error("expected publication deadline")
						}

						return tt.publishErr
					},
				)

			if tt.publishErr != nil {
				mockLogger.EXPECT().
					ErrorContext(
						gomock.Any(),
						"publish trip completed event failed",
						gomock.Any(),
						gomock.Any(),
						gomock.Any(),
						gomock.Any(),
						gomock.Any(),
						tt.publishErr,
					)
			}

			got, err := uc.Execute(context.Background(), id)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if got != expected {
				t.Errorf("got %p, want %p", got, expected)
			}
		})
	}
}

func TestExecute_AlreadyCompleted(t *testing.T) {
	ctrl := gomock.NewController(t)

	mockRepo := NewMockTripRepository(ctrl)
	mockTx := NewMockTxManager(ctrl)
	mockMetrics := NewMockMetrics(ctrl)
	mockPublisher := NewMockEventPublisher(ctrl)

	uc := finish.New(
		mockRepo,
		mockTx,
		mockMetrics,
		slog.New(slog.NewTextHandler(io.Discard, nil)),
		mockPublisher,
	)

	id := uuid.New()

	mockRepo.EXPECT().
		GetByID(gomock.Any(), id).
		Return(&model.Trip{
			ID:     id,
			Status: string(trip.StatusCompleted),
		}, nil)

	mockTx.EXPECT().
		Do(gomock.Any(), gomock.Any()).
		DoAndReturn(
			func(ctx context.Context, fn func(context.Context) error) error {
				return fn(ctx)
			},
		)

	_, err := uc.Execute(context.Background(), id)
	if !errors.Is(err, trip.ErrTripCompleted) {
		t.Fatalf("err = %v, want ErrTripCompleted", err)
	}
}

func TestExecute_NotFound(t *testing.T) {
	ctrl := gomock.NewController(t)

	mockRepo := NewMockTripRepository(ctrl)
	mockTx := NewMockTxManager(ctrl)
	mockMetrics := NewMockMetrics(ctrl)
	mockPublisher := NewMockEventPublisher(ctrl)

	uc := finish.New(
		mockRepo,
		mockTx,
		mockMetrics,
		slog.New(slog.NewTextHandler(io.Discard, nil)),
		mockPublisher,
	)

	id := uuid.New()

	mockRepo.EXPECT().
		GetByID(gomock.Any(), id).
		Return(nil, trip.ErrTripNotFound)

	mockTx.EXPECT().
		Do(gomock.Any(), gomock.Any()).
		DoAndReturn(
			func(ctx context.Context, fn func(context.Context) error) error {
				return fn(ctx)
			},
		)

	_, err := uc.Execute(context.Background(), id)
	if !errors.Is(err, trip.ErrTripNotFound) {
		t.Fatalf("err = %v, want ErrTripNotFound", err)
	}
}

func TestExecute_CommitFailed(t *testing.T) {
	ctrl := gomock.NewController(t)

	mockRepo := NewMockTripRepository(ctrl)
	mockTx := NewMockTxManager(ctrl)
	mockMetrics := NewMockMetrics(ctrl)
	mockPublisher := NewMockEventPublisher(ctrl)

	uc := finish.New(
		mockRepo,
		mockTx,
		mockMetrics,
		slog.New(slog.NewTextHandler(io.Discard, nil)),
		mockPublisher,
	)

	id := uuid.New()
	expectedErr := errors.New("commit failed")

	mockRepo.EXPECT().
		GetByID(gomock.Any(), id).
		Return(&model.Trip{
			ID:     id,
			Status: string(trip.StatusActive),
		}, nil)

	mockRepo.EXPECT().
		Update(gomock.Any(), gomock.Any()).
		Return(&model.Trip{
			ID:     id,
			Status: string(trip.StatusCompleted),
		}, nil)

	mockTx.EXPECT().
		Do(gomock.Any(), gomock.Any()).
		DoAndReturn(
			func(ctx context.Context, fn func(context.Context) error) error {
				if err := fn(ctx); err != nil {
					return err
				}

				return expectedErr
			},
		)

	got, err := uc.Execute(context.Background(), id)

	if !errors.Is(err, expectedErr) {
		t.Errorf("expected %v, got %v", expectedErr, err)
	}

	if got != nil {
		t.Error("expected nil trip")
	}
}
