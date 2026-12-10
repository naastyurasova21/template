package list

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/naastyurasova21/template/api"
	domaintrip "github.com/naastyurasova21/template/internal/domain/trip"
	"github.com/naastyurasova21/template/internal/model"
)

type fakeUsecase struct {
	positions []model.TripPosition
	err       error
	called    bool
	tripID    uuid.UUID
}

func (f *fakeUsecase) Execute(_ context.Context, tripID uuid.UUID) ([]model.TripPosition, error) {
	f.called = true
	f.tripID = tripID

	return f.positions, f.err
}

func newTestHandler(uc Usecase) *Handler {
	return New(uc, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func TestListTripPositionsSuccess(t *testing.T) {
	tripID := uuid.New()
	now := time.Now().UTC()

	uc := &fakeUsecase{
		positions: []model.TripPosition{
			{
				ID:         1,
				TripID:     tripID,
				Latitude:   55.75,
				Longitude:  37.61,
				RecordedAt: now,
			},
			{
				ID:         2,
				TripID:     tripID,
				Latitude:   55.76,
				Longitude:  37.62,
				RecordedAt: now.Add(time.Minute),
			},
		},
	}

	handler := newTestHandler(uc)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/trips/"+tripID.String()+"/positions", nil)
	rec := httptest.NewRecorder()

	handler.ListTripPositions(rec, req, tripID)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", got)
	}

	if !uc.called || uc.tripID != tripID {
		t.Fatal("usecase was not called with the expected trip ID")
	}

	var response api.TripPositionsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if len(response.Positions) != 2 {
		t.Fatalf("positions count = %d, want 2", len(response.Positions))
	}

	if response.Positions[0].Id != 1 || response.Positions[1].Id != 2 {
		t.Errorf("unexpected position IDs: %+v", response.Positions)
	}

	if response.Positions[0].TripId != tripID {
		t.Errorf("trip ID = %v, want %v", response.Positions[0].TripId, tripID)
	}

	if response.Positions[0].Coordinates.Latitude != 55.75 {
		t.Errorf("latitude = %v, want 55.75", response.Positions[0].Coordinates.Latitude)
	}

	if !response.Positions[0].RecordedAt.Equal(now) {
		t.Errorf("recorded_at = %v, want %v", response.Positions[0].RecordedAt, now)
	}
}

func TestListTripPositionsEmpty(t *testing.T) {
	tripID := uuid.New()
	uc := &fakeUsecase{
		positions: []model.TripPosition{},
	}

	handler := newTestHandler(uc)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/trips/"+tripID.String()+"/positions", nil)
	rec := httptest.NewRecorder()

	handler.ListTripPositions(rec, req, tripID)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}

	if got := rec.Body.String(); got != "{\"positions\":[]}\n" {
		t.Errorf("body = %q, want empty positions array", got)
	}
}

func TestListTripPositionsNotFound(t *testing.T) {
	tripID := uuid.New()
	uc := &fakeUsecase{
		err: domaintrip.ErrTripNotFound,
	}

	handler := newTestHandler(uc)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/trips/"+tripID.String()+"/positions", nil)
	rec := httptest.NewRecorder()

	handler.ListTripPositions(rec, req, tripID)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404: %s", rec.Code, rec.Body.String())
	}

	if got := rec.Header().Get("Content-Type"); got != "application/problem+json" {
		t.Errorf("Content-Type = %q, want application/problem+json", got)
	}

	var problem api.Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
		t.Fatalf("decode problem: %v", err)
	}

	if problem.Code != "trip_not_found" {
		t.Errorf("problem code = %q, want trip_not_found", problem.Code)
	}
}

func TestListTripPositionsInternalError(t *testing.T) {
	tripID := uuid.New()
	uc := &fakeUsecase{
		err: errors.New("database unavailable"),
	}

	handler := newTestHandler(uc)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/trips/"+tripID.String()+"/positions", nil)
	rec := httptest.NewRecorder()

	handler.ListTripPositions(rec, req, tripID)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500: %s", rec.Code, rec.Body.String())
	}

	if got := rec.Header().Get("Content-Type"); got != "application/problem+json" {
		t.Errorf("Content-Type = %q, want application/problem+json", got)
	}
}
