package create_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/naastyurasova21/template/api"
	domaintrip "github.com/naastyurasova21/template/internal/domain/trip"
	positionhandler "github.com/naastyurasova21/template/internal/http/trip/position/create"
	"github.com/naastyurasova21/template/internal/model"
	positioncreate "github.com/naastyurasova21/template/internal/usecase/trip/position/create"
)

type fakeUsecase struct {
	execute func(context.Context, positioncreate.Input) (*model.TripPosition, error)
}

func (f *fakeUsecase) Execute(ctx context.Context, in positioncreate.Input) (*model.TripPosition, error) {
	return f.execute(ctx, in)
}

func TestCreateTripPositionSuccess(t *testing.T) {
	tripID := uuid.New()
	recordedAt := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)

	uc := &fakeUsecase{
		execute: func(ctx context.Context, in positioncreate.Input) (*model.TripPosition, error) {
			if in.TripID != tripID {
				t.Errorf("TripID = %v, want %v", in.TripID, tripID)
			}

			if in.Latitude != 59.9343 || in.Longitude != 30.3351 {
				t.Errorf("unexpected coordinates: %v, %v", in.Latitude, in.Longitude)
			}

			if !in.RecordedAt.Equal(recordedAt) {
				t.Errorf("RecordedAt = %v, want %v", in.RecordedAt, recordedAt)
			}

			return &model.TripPosition{
				ID:         42,
				TripID:     in.TripID,
				Latitude:   in.Latitude,
				Longitude:  in.Longitude,
				RecordedAt: in.RecordedAt,
			}, nil
		},
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := positionhandler.New(uc, logger)

	body := `{
		"coordinates": {
			"latitude": 59.9343,
			"longitude": 30.3351
		},
		"recorded_at": "2026-11-28T12:00:00Z"
	}`

	req := httptest.NewRequest(http.MethodPost, "/api/v1/trips/"+tripID.String()+"/positions", strings.NewReader(body))
	rec := httptest.NewRecorder()

	handler.CreateTripPosition(rec, req, tripID)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body = %s", rec.Code, rec.Body.String())
	}

	if rec.Header().Get("Content-Type") != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", rec.Header().Get("Content-Type"))
	}

	var response api.TripPosition

	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if response.Id != 42 {
		t.Errorf("position ID = %d, want 42", response.Id)
	}

	if response.TripId != tripID {
		t.Errorf("trip ID = %v, want %v", response.TripId, tripID)
	}

	if response.Coordinates.Latitude != 59.9343 || response.Coordinates.Longitude != 30.3351 {
		t.Errorf("unexpected response coordinates: %+v", response.Coordinates)
	}

	if !response.RecordedAt.Equal(recordedAt) {
		t.Errorf("recorded_at = %v, want %v", response.RecordedAt, recordedAt)
	}
}

func TestCreateTripPositionInvalidRequest(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{
			name: "invalid JSON",
			body: `{"coordinates":`,
		},
		{
			name: "missing coordinates",
			body: `{"recorded_at":"2026-11-28T12:00:00Z"}`,
		},
		{
			name: "missing recorded at",
			body: `{"coordinates":{"latitude":59,"longitude":30}}`,
		},
		{
			name: "missing latitude",
			body: `{"coordinates":{"longitude":30},"recorded_at":"2026-11-28T12:00:00Z"}`,
		},
		{
			name: "missing longitude",
			body: `{"coordinates":{"latitude":59},"recorded_at":"2026-11-28T12:00:00Z"}`,
		},
		{
			name: "null coordinates",
			body: `{"coordinates":null,"recorded_at":"2026-11-28T12:00:00Z"}`,
		},
		{
			name: "unknown field",
			body: `{"coordinates":{"latitude":59,"longitude":30},"recorded_at":"2026-11-28T12:00:00Z","extra":1}`,
		},
		{
			name: "invalid date",
			body: `{"coordinates":{"latitude":59,"longitude":30},"recorded_at":"yesterday"}`,
		},
		{
			name: "multiple JSON objects",
			body: `{"coordinates":{"latitude":59,"longitude":30},"recorded_at":"2026-11-28T12:00:00Z"}{}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false

			uc := &fakeUsecase{
				execute: func(context.Context, positioncreate.Input) (*model.TripPosition, error) {
					called = true
					return nil, nil
				},
			}

			logger := slog.New(slog.NewTextHandler(io.Discard, nil))
			handler := positionhandler.New(uc, logger)

			req := httptest.NewRequest(http.MethodPost, "/api/v1/trips/positions", strings.NewReader(tt.body))
			rec := httptest.NewRecorder()

			handler.CreateTripPosition(rec, req, uuid.New())

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400; body = %s", rec.Code, rec.Body.String())
			}

			if called {
				t.Fatal("usecase must not be called for invalid request")
			}

			if rec.Header().Get("Content-Type") != "application/problem+json" {
				t.Errorf("Content-Type = %q, want application/problem+json", rec.Header().Get("Content-Type"))
			}

			var problem api.Problem
			if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
				t.Fatalf("decode problem: %v", err)
			}

			if problem.Code != "invalid_request" {
				t.Errorf("problem code = %q, want invalid_request", problem.Code)
			}
		})
	}
}

func TestCreateTripPositionDomainErrors(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
	}{
		{
			name:       "trip not found",
			err:        domaintrip.ErrTripNotFound,
			wantStatus: http.StatusNotFound,
			wantCode:   "trip_not_found",
		},
		{
			name:       "trip completed",
			err:        domaintrip.ErrTripCompleted,
			wantStatus: http.StatusConflict,
			wantCode:   "trip_completed",
		},
		{
			name:       "internal error",
			err:        errors.New("database unavailable"),
			wantStatus: http.StatusInternalServerError,
			wantCode:   "internal_error",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := &fakeUsecase{
				execute: func(context.Context, positioncreate.Input) (*model.TripPosition, error) {
					return nil, tt.err
				},
			}

			logger := slog.New(slog.NewTextHandler(io.Discard, nil))
			handler := positionhandler.New(uc, logger)

			body := `{
				"coordinates":{"latitude":59.9343,"longitude":30.3351},
				"recorded_at":"2026-11-28T12:00:00Z"
			}`

			req := httptest.NewRequest(http.MethodPost, "/api/v1/trips/positions", strings.NewReader(body))
			rec := httptest.NewRecorder()

			handler.CreateTripPosition(rec, req, uuid.New())

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d; body = %s", rec.Code, tt.wantStatus, rec.Body.String())
			}

			if rec.Header().Get("Content-Type") != "application/problem+json" {
				t.Errorf("Content-Type = %q, want application/problem+json", rec.Header().Get("Content-Type"))
			}

			var problem api.Problem
			if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
				t.Fatalf("decode problem: %v", err)
			}

			if problem.Code != tt.wantCode {
				t.Errorf("problem code = %q, want %q", problem.Code, tt.wantCode)
			}
		})
	}
}

func TestCreateTripPositionValidationErrors(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{
			name: "invalid latitude",
			body: `{"coordinates":{"latitude":100,"longitude":30},"recorded_at":"2026-11-28T12:00:00Z"}`,
		},
		{
			name: "invalid longitude",
			body: `{"coordinates":{"latitude":59,"longitude":200},"recorded_at":"2026-11-28T12:00:00Z"}`,
		},
		{
			name: "recorded at in future",
			body: `{"coordinates":{"latitude":59,"longitude":30},"recorded_at":"2099-01-01T12:00:00Z"}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := positioncreate.New(
				&validationRepository{},
				&validationTxManager{},
				noopPositionQueue{},
				noopPositionMetrics{},
			)

			logger := slog.New(slog.NewTextHandler(io.Discard, nil))
			handler := positionhandler.New(uc, logger)

			req := httptest.NewRequest(http.MethodPost, "/api/v1/trips/positions", strings.NewReader(tt.body))
			rec := httptest.NewRecorder()

			handler.CreateTripPosition(rec, req, uuid.New())

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400; body = %s", rec.Code, rec.Body.String())
			}

			var problem api.Problem
			if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
				t.Fatalf("decode problem: %v", err)
			}

			if problem.Code != "invalid_request" {
				t.Errorf("problem code = %q, want invalid_request", problem.Code)
			}
		})
	}
}

type validationRepository struct{}

func (r *validationRepository) SavePosition(context.Context, model.TripPosition) (*model.TripPosition, error) {
	panic("repository must not be called")
}

type validationTxManager struct{}

func (m *validationTxManager) Do(context.Context, func(context.Context) error) error {
	panic("transaction must not be started")
}

type noopPositionQueue struct{}

func (noopPositionQueue) Cancel(_ uuid.UUID) bool {
	return false
}

type noopPositionMetrics struct{}

func (noopPositionMetrics) IncPositionSaved(_ context.Context) {}

func (noopPositionMetrics) IncPositionRequest(_ context.Context, _ string) {}
