package create_test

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
	"github.com/naastyurasova21/template/internal/grpc/trip/create"
	"github.com/naastyurasova21/template/internal/model"
	createUC "github.com/naastyurasova21/template/internal/usecase/trip/create"
)

func validRequest() *tripv1.CreateTripRequest {
	return &tripv1.CreateTripRequest{
		UserId:   uuid.NewString(),
		DriverId: uuid.NewString(),
		StartPoint: &tripv1.Coordinates{
			Latitude:  55.75,
			Longitude: 37.61,
		},
		EndPoint: &tripv1.Coordinates{
			Latitude:  55.80,
			Longitude: 37.70,
		},
		Price: 1500,
	}
}

func TestCreateTrip_Success(t *testing.T) {
	ctrl := gomock.NewController(t)
	mockUC := NewMockUseCase(ctrl)
	h := create.New(mockUC)

	req := validRequest()

	input := createUC.Input{
		UserID:   uuid.MustParse(req.GetUserId()),
		DriverID: uuid.MustParse(req.GetDriverId()),
		StartLat: 55.75,
		StartLon: 37.61,
		EndLat:   55.80,
		EndLon:   37.70,
		Price:    1500,
	}

	expected := &model.Trip{
		ID:             uuid.New(),
		UserID:         input.UserID,
		DriverID:       input.DriverID,
		StartLatitude:  input.StartLat,
		StartLongitude: input.StartLon,
		EndLatitude:    input.EndLat,
		EndLongitude:   input.EndLon,
		Price:          input.Price,
		Status:         string(trip.StatusActive),
	}

	mockUC.EXPECT().
		Execute(gomock.Any(), input).
		Return(expected, nil).
		Times(1)

	got, err := h.CreateTrip(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if got == nil {
		t.Fatal("response is nil")
	}

	if got.GetId() != expected.ID.String() {
		t.Error("unexpected trip ID")
	}

	if got.GetUserId() != req.GetUserId() {
		t.Error("unexpected user ID")
	}

	if got.GetDriverId() != req.GetDriverId() {
		t.Error("unexpected driver ID")
	}

	if got.GetPrice() != req.GetPrice() {
		t.Error("unexpected price")
	}

	if got.GetStatus() != tripv1.TripStatus_TRIP_STATUS_ACTIVE {
		t.Error("unexpected status")
	}

	if got.GetStartPoint().GetLatitude() != input.StartLat ||
		got.GetStartPoint().GetLongitude() != input.StartLon {
		t.Error("unexpected start point")
	}

	if got.GetEndPoint().GetLatitude() != input.EndLat ||
		got.GetEndPoint().GetLongitude() != input.EndLon {
		t.Error("unexpected end point")
	}
}

func TestCreateTrip_InvalidArgument(t *testing.T) {
	tests := []struct {
		name   string
		change func(*tripv1.CreateTripRequest)
	}{
		{
			name: "invalid user UUID",
			change: func(req *tripv1.CreateTripRequest) {
				req.UserId = "invalid"
			},
		},
		{
			name: "zero user UUID",
			change: func(req *tripv1.CreateTripRequest) {
				req.UserId = uuid.Nil.String()
			},
		},
		{
			name: "invalid driver UUID",
			change: func(req *tripv1.CreateTripRequest) {
				req.DriverId = "invalid"
			},
		},
		{
			name: "zero driver UUID",
			change: func(req *tripv1.CreateTripRequest) {
				req.DriverId = uuid.Nil.String()
			},
		},
		{
			name: "missing start point",
			change: func(req *tripv1.CreateTripRequest) {
				req.StartPoint = nil
			},
		},
		{
			name: "missing end point",
			change: func(req *tripv1.CreateTripRequest) {
				req.EndPoint = nil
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

			var req *tripv1.CreateTripRequest

			if tt.change != nil {
				req = validRequest()
				tt.change(req)
			}

			mockUC.EXPECT().
				Execute(gomock.Any(), gomock.Any()).
				Times(0)

			got, err := h.CreateTrip(context.Background(), req)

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

func TestCreateTrip_Errors(t *testing.T) {
	tests := []struct {
		name string
		err  error
		code codes.Code
	}{
		{
			name: "validation error",
			err: &trip.ValidationError{
				Field:   "price",
				Message: "must be positive",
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

			got, err := h.CreateTrip(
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
