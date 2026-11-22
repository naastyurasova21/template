package finish_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"go.uber.org/mock/gomock"

	"github.com/naastyurasova21/template/api"
	"github.com/naastyurasova21/template/internal/domain/trip"
	"github.com/naastyurasova21/template/internal/http/trip/finish"
	"github.com/naastyurasova21/template/internal/model"
)

func TestFinishTrip_Success(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockUC := NewMockUsecase(ctrl)
	h := finish.New(mockUC, slog.Default())

	id := uuid.New()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/trips/"+id.String()+"/finish", nil)
	rr := httptest.NewRecorder()

	mockUC.EXPECT().Execute(gomock.Any(), id).Return(&model.Trip{
		ID:     id,
		Status: string(trip.StatusCompleted),
	}, nil)

	h.FinishTrip(rr, req, id)

	if rr.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rr.Code, http.StatusOK)
	}
}

func TestFinishTrip_AlreadyCompleted(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockUC := NewMockUsecase(ctrl)
	h := finish.New(mockUC, slog.Default())

	id := uuid.New()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/trips/"+id.String()+"/finish", nil)
	rr := httptest.NewRecorder()

	mockUC.EXPECT().Execute(gomock.Any(), id).Return(nil, trip.ErrTripCompleted)

	h.FinishTrip(rr, req, id)

	if rr.Code != http.StatusConflict {
		t.Errorf("status = %d, want %d", rr.Code, http.StatusConflict)
	}
}

func TestFinishTrip_Errors(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
	}{
		{
			name:       "trip not found",
			err:        trip.ErrTripNotFound,
			wantStatus: http.StatusNotFound,
			wantCode:   "trip_not_found",
		},
		{
			name:       "trip completed",
			err:        trip.ErrTripCompleted,
			wantStatus: http.StatusConflict,
			wantCode:   "trip_completed",
		},
		{
			name:       "internal error",
			err:        errors.New("database connection failed"),
			wantStatus: http.StatusInternalServerError,
			wantCode:   "internal_error",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			mockUC := NewMockUsecase(ctrl)
			h := finish.New(mockUC, slog.Default())

			id := uuid.New()
			req := httptest.NewRequest(
				http.MethodPost,
				"/api/v1/trips/"+id.String()+"/finish",
				nil,
			)
			rr := httptest.NewRecorder()

			mockUC.EXPECT().
				Execute(gomock.Any(), id).
				Return(nil, tt.err)

			h.FinishTrip(rr, req, id)

			if rr.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rr.Code, tt.wantStatus)
			}

			if got := rr.Header().Get("Content-Type"); got != "application/problem+json" {
				t.Errorf("Content-Type = %q, want application/problem+json", got)
			}

			var problem api.Problem
			if err := json.Unmarshal(rr.Body.Bytes(), &problem); err != nil {
				t.Fatalf("decode Problem: %v", err)
			}

			if problem.Code != tt.wantCode {
				t.Errorf("code = %q, want %q", problem.Code, tt.wantCode)
			}

			if bytes.Contains(rr.Body.Bytes(), []byte("database connection failed")) {
				t.Error("response contains internal error details")
			}
		})
	}
}
