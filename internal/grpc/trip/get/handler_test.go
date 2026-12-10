package get_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/naastyurasova21/template/internal/domain/trip"
	tripv1 "github.com/naastyurasova21/template/internal/generated/trip/v1"
	"github.com/naastyurasova21/template/internal/grpc/trip/get"
	"github.com/naastyurasova21/template/internal/model"
)

func TestGetTrip_Success(t *testing.T) {
	ctrl := gomock.NewController(t)
	mockUC := NewMockUseCase(ctrl)
	h := get.New(mockUC)

	id := uuid.New()

	mockUC.EXPECT().
		Execute(gomock.Any(), id).
		Return(&model.Trip{
			ID:     id,
			Status: string(trip.StatusActive),
			Price:  1500,
		}, nil).
		Times(1)

	got, err := h.GetTrip(
		context.Background(),
		&tripv1.GetTripRequest{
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
		t.Errorf("id = %q, want %q", got.GetId(), id.String())
	}

	if got.GetStatus() != tripv1.TripStatus_TRIP_STATUS_ACTIVE {
		t.Errorf("unexpected status: %v", got.GetStatus())
	}

	if got.GetPrice() != 1500 {
		t.Errorf("price = %d, want 1500", got.GetPrice())
	}
}

func TestGetTrip_InvalidArgument(t *testing.T) {
	tests := []struct {
		name string
		req  *tripv1.GetTripRequest
	}{
		{
			name: "invalid UUID",
			req:  &tripv1.GetTripRequest{TripId: "invalid"},
		},
		{
			name: "empty UUID",
			req:  &tripv1.GetTripRequest{},
		},
		{
			name: "zero UUID",
			req:  &tripv1.GetTripRequest{TripId: uuid.Nil.String()},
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
			h := get.New(mockUC)

			mockUC.EXPECT().
				Execute(gomock.Any(), gomock.Any()).
				Times(0)

			got, err := h.GetTrip(context.Background(), tt.req)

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

func TestGetTrip_Errors(t *testing.T) {
	tests := []struct {
		name string
		err  error
		code codes.Code
	}{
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
			h := get.New(mockUC)

			id := uuid.New()

			mockUC.EXPECT().
				Execute(gomock.Any(), id).
				Return(nil, tt.err).
				Times(1)

			got, err := h.GetTrip(
				context.Background(),
				&tripv1.GetTripRequest{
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
