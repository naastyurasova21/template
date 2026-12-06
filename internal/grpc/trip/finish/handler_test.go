package finish_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/naastyurasova21/template/internal/domain/trip"
	tripv1 "github.com/naastyurasova21/template/internal/generated/trip/v1"
	"github.com/naastyurasova21/template/internal/grpc/trip/finish"
	"github.com/naastyurasova21/template/internal/model"
)

func TestFinishTrip_Success(t *testing.T) {
	ctrl := gomock.NewController(t)
	mockUC := NewMockUseCase(ctrl)
	h := finish.New(mockUC)

	id := uuid.New()
	finishedAt := time.Now().UTC()

	expected := &model.Trip{
		ID:         id,
		Status:     string(trip.StatusCompleted),
		Price:      1500,
		StartedAt:  finishedAt.Add(-time.Hour),
		FinishedAt: &finishedAt,
	}

	mockUC.EXPECT().
		Execute(gomock.Any(), id).
		Return(expected, nil).
		Times(1)

	got, err := h.FinishTrip(
		context.Background(),
		&tripv1.FinishTripRequest{
			TripId: id.String(),
		},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if got == nil {
		t.Fatal("response is nil")
	}

	if got.GetId() != id.String() {
		t.Error("unexpected trip ID")
	}

	if got.GetStatus() != tripv1.TripStatus_TRIP_STATUS_COMPLETED {
		t.Error("unexpected trip status")
	}

	if got.GetPrice() != expected.Price {
		t.Error("unexpected price")
	}

	if got.GetFinishedAt() == nil ||
		!got.GetFinishedAt().AsTime().Equal(finishedAt) {
		t.Error("unexpected finished_at")
	}

	if got.GetStartedAt() == nil ||
		!got.GetStartedAt().AsTime().Equal(expected.StartedAt) {
		t.Error("unexpected started_at")
	}
}

func TestFinishTrip_InvalidArgument(t *testing.T) {
	tests := []struct {
		name string
		req  *tripv1.FinishTripRequest
	}{
		{
			name: "invalid UUID",
			req:  &tripv1.FinishTripRequest{TripId: "invalid"},
		},
		{
			name: "empty UUID",
			req:  &tripv1.FinishTripRequest{},
		},
		{
			name: "zero UUID",
			req: &tripv1.FinishTripRequest{
				TripId: uuid.Nil.String(),
			},
		},
		{
			name: "nil request",
			req:  nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			mockUC := NewMockUseCase(ctrl)
			h := finish.New(mockUC)

			mockUC.EXPECT().
				Execute(gomock.Any(), gomock.Any()).
				Times(0)

			got, err := h.FinishTrip(context.Background(), tt.req)

			if status.Code(err) != codes.InvalidArgument {
				t.Errorf(
					"code = %v, want InvalidArgument",
					status.Code(err),
				)
			}

			if got != nil {
				t.Error("expected nil response")
			}
		})
	}
}

func TestFinishTrip_Errors(t *testing.T) {
	tests := []struct {
		name string
		err  error
		code codes.Code
	}{
		{
			name: "validation error",
			err: &trip.ValidationError{
				Field:   "trip_id",
				Message: "invalid trip ID",
			},
			code: codes.InvalidArgument,
		},
		{
			name: "trip not found",
			err:  trip.ErrTripNotFound,
			code: codes.NotFound,
		},
		{
			name: "trip completed",
			err:  trip.ErrTripCompleted,
			code: codes.FailedPrecondition,
		},
		{
			name: "driver busy",
			err:  trip.ErrDriverBusy,
			code: codes.AlreadyExists,
		},
		{
			name: "internal error",
			err:  errors.New("database connection failed"),
			code: codes.Internal,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			mockUC := NewMockUseCase(ctrl)
			h := finish.New(mockUC)

			id := uuid.New()

			mockUC.EXPECT().
				Execute(gomock.Any(), id).
				Return(nil, tt.err).
				Times(1)

			got, err := h.FinishTrip(
				context.Background(),
				&tripv1.FinishTripRequest{
					TripId: id.String(),
				},
			)

			if status.Code(err) != tt.code {
				t.Errorf(
					"code = %v, want %v",
					status.Code(err),
					tt.code,
				)
			}

			if got != nil {
				t.Error("expected nil response")
			}

			if tt.code == codes.Internal &&
				status.Convert(err).Message() != "internal server error" {
				t.Error("unexpected internal error message")
			}
		})
	}
}
