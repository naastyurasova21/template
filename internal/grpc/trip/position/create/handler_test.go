package create_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/naastyurasova21/template/internal/domain/trip"
	tripv1 "github.com/naastyurasova21/template/internal/generated/trip/v1"
	"github.com/naastyurasova21/template/internal/grpc/trip/position/create"
	"github.com/naastyurasova21/template/internal/model"
	positioncreate "github.com/naastyurasova21/template/internal/usecase/trip/position/create"
)

func validRequest() *tripv1.AddPositionRequest {
	return &tripv1.AddPositionRequest{
		TripId: uuid.NewString(),
		Coordinates: &tripv1.Coordinates{
			Latitude:  55.75,
			Longitude: 37.61,
		},
		RecordedAt: timestamppb.New(
			time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC),
		),
	}
}

func TestAddPosition_Success(t *testing.T) {
	ctrl := gomock.NewController(t)
	mockUC := NewMockUseCase(ctrl)
	h := create.New(mockUC)

	req := validRequest()

	input := positioncreate.Input{
		TripID:     uuid.MustParse(req.GetTripId()),
		Latitude:   55.75,
		Longitude:  37.61,
		RecordedAt: req.GetRecordedAt().AsTime(),
	}

	expected := &model.TripPosition{
		ID:         1,
		TripID:     input.TripID,
		Latitude:   input.Latitude,
		Longitude:  input.Longitude,
		RecordedAt: input.RecordedAt,
	}

	mockUC.EXPECT().
		Execute(gomock.Any(), input).
		Return(expected, nil).
		Times(1)

	got, err := h.AddPosition(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if got == nil {
		t.Fatal("response is nil")
	}

	if got.GetId() != expected.ID {
		t.Error("unexpected position ID")
	}

	if got.GetTripId() != req.GetTripId() {
		t.Error("unexpected trip ID")
	}

	if got.GetCoordinates().GetLatitude() != input.Latitude ||
		got.GetCoordinates().GetLongitude() != input.Longitude {
		t.Error("unexpected coordinates")
	}

	if got.GetRecordedAt() == nil ||
		!got.GetRecordedAt().AsTime().Equal(input.RecordedAt) {
		t.Error("unexpected recorded_at")
	}
}

func TestAddPosition_InvalidArgument(t *testing.T) {
	tests := []struct {
		name   string
		change func(*tripv1.AddPositionRequest)
	}{
		{
			name: "invalid UUID",
			change: func(req *tripv1.AddPositionRequest) {
				req.TripId = "invalid"
			},
		},
		{
			name: "empty UUID",
			change: func(req *tripv1.AddPositionRequest) {
				req.TripId = ""
			},
		},
		{
			name: "zero UUID",
			change: func(req *tripv1.AddPositionRequest) {
				req.TripId = uuid.Nil.String()
			},
		},
		{
			name: "missing coordinates",
			change: func(req *tripv1.AddPositionRequest) {
				req.Coordinates = nil
			},
		},
		{
			name: "missing timestamp",
			change: func(req *tripv1.AddPositionRequest) {
				req.RecordedAt = nil
			},
		},
		{
			name: "invalid timestamp seconds",
			change: func(req *tripv1.AddPositionRequest) {
				req.RecordedAt = &timestamppb.Timestamp{
					Seconds: 253402300800,
				}
			},
		},
		{
			name: "invalid timestamp nanos",
			change: func(req *tripv1.AddPositionRequest) {
				req.RecordedAt.Nanos = 1000000000
			},
		},
		{
			name: "nil request",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			mockUC := NewMockUseCase(ctrl)
			h := create.New(mockUC)

			var req *tripv1.AddPositionRequest

			if tt.change != nil {
				req = validRequest()
				tt.change(req)
			}

			mockUC.EXPECT().
				Execute(gomock.Any(), gomock.Any()).
				Times(0)

			got, err := h.AddPosition(context.Background(), req)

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

func TestAddPosition_Errors(t *testing.T) {
	tests := []struct {
		name string
		err  error
		code codes.Code
	}{
		{
			name: "validation error",
			err: &trip.ValidationError{
				Field:   "latitude",
				Message: "invalid latitude",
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
			h := create.New(mockUC)

			mockUC.EXPECT().
				Execute(gomock.Any(), gomock.Any()).
				Return(nil, tt.err).
				Times(1)

			got, err := h.AddPosition(
				context.Background(),
				validRequest(),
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
