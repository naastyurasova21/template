package list_test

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
	"github.com/naastyurasova21/template/internal/grpc/trip/position/list"
	"github.com/naastyurasova21/template/internal/model"
)

func TestListPositions_Success(t *testing.T) {
	ctrl := gomock.NewController(t)
	mockUC := NewMockUseCase(ctrl)
	h := list.New(mockUC)

	id := uuid.New()
	now := time.Now().UTC()

	positions := []model.TripPosition{
		{
			ID:         1,
			TripID:     id,
			Latitude:   55.75,
			Longitude:  37.61,
			RecordedAt: now,
		},
		{
			ID:         2,
			TripID:     id,
			Latitude:   55.80,
			Longitude:  37.70,
			RecordedAt: now.Add(time.Minute),
		},
	}

	mockUC.EXPECT().
		Execute(gomock.Any(), id).
		Return(positions, nil).
		Times(1)

	got, err := h.ListPositions(
		context.Background(),
		&tripv1.ListPositionsRequest{
			TripId: id.String(),
		},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if got == nil {
		t.Fatal("response is nil")
	}

	if len(got.GetPositions()) != len(positions) {
		t.Fatalf(
			"positions count = %d, want %d",
			len(got.GetPositions()),
			len(positions),
		)
	}

	for i, p := range got.GetPositions() {
		expected := positions[i]

		if p.GetId() != expected.ID {
			t.Errorf("position %d: unexpected ID", i)
		}

		if p.GetTripId() != expected.TripID.String() {
			t.Errorf("position %d: unexpected trip ID", i)
		}

		if p.GetCoordinates().GetLatitude() != expected.Latitude ||
			p.GetCoordinates().GetLongitude() != expected.Longitude {
			t.Errorf("position %d: unexpected coordinates", i)
		}

		if p.GetRecordedAt() == nil ||
			!p.GetRecordedAt().AsTime().Equal(expected.RecordedAt) {
			t.Errorf("position %d: unexpected recorded_at", i)
		}
	}
}

func TestListPositions_Empty(t *testing.T) {
	ctrl := gomock.NewController(t)
	mockUC := NewMockUseCase(ctrl)
	h := list.New(mockUC)

	id := uuid.New()

	mockUC.EXPECT().
		Execute(gomock.Any(), id).
		Return(nil, nil).
		Times(1)

	got, err := h.ListPositions(
		context.Background(),
		&tripv1.ListPositionsRequest{
			TripId: id.String(),
		},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if got == nil {
		t.Fatal("response is nil")
	}

	if len(got.GetPositions()) != 0 {
		t.Error("expected empty positions list")
	}
}

func TestListPositions_InvalidArgument(t *testing.T) {
	tests := []struct {
		name string
		req  *tripv1.ListPositionsRequest
	}{
		{
			name: "invalid UUID",
			req:  &tripv1.ListPositionsRequest{TripId: "invalid"},
		},
		{
			name: "empty UUID",
			req:  &tripv1.ListPositionsRequest{},
		},
		{
			name: "zero UUID",
			req: &tripv1.ListPositionsRequest{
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
			h := list.New(mockUC)

			mockUC.EXPECT().
				Execute(gomock.Any(), gomock.Any()).
				Times(0)

			got, err := h.ListPositions(
				context.Background(),
				tt.req,
			)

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

func TestListPositions_Errors(t *testing.T) {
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
			h := list.New(mockUC)

			id := uuid.New()

			mockUC.EXPECT().
				Execute(gomock.Any(), id).
				Return(nil, tt.err).
				Times(1)

			got, err := h.ListPositions(
				context.Background(),
				&tripv1.ListPositionsRequest{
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
