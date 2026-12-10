package domainerror_test

import (
	"errors"
	"fmt"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/naastyurasova21/template/internal/domain/trip"
	"github.com/naastyurasova21/template/internal/grpc/domainerror"
)

func TestToGRPC(t *testing.T) {
	tests := []struct {
		name string
		err  error
		code codes.Code
	}{
		{
			name: "validation",
			err: &trip.ValidationError{
				Field:   "price",
				Message: "must be positive",
			},
			code: codes.InvalidArgument,
		},
		{
			name: "not found",
			err:  trip.ErrTripNotFound,
			code: codes.NotFound,
		},
		{
			name: "completed",
			err:  trip.ErrTripCompleted,
			code: codes.FailedPrecondition,
		},
		{
			name: "driver busy",
			err:  trip.ErrDriverBusy,
			code: codes.AlreadyExists,
		},
		{
			name: "internal",
			err:  errors.New("database error"),
			code: codes.Internal,
		},
		{
			name: "wrapped not found",
			err: fmt.Errorf(
				"repository: %w",
				trip.ErrTripNotFound,
			),
			code: codes.NotFound,
		},
		{
			name: "wrapped completed",
			err: fmt.Errorf(
				"usecase: %w",
				trip.ErrTripCompleted,
			),
			code: codes.FailedPrecondition,
		},
		{
			name: "wrapped driver busy",
			err: fmt.Errorf(
				"repository: %w",
				trip.ErrDriverBusy,
			),
			code: codes.AlreadyExists,
		},
		{
			name: "wrapped validation",
			err: fmt.Errorf(
				"usecase: %w",
				&trip.ValidationError{
					Field:   "price",
					Message: "must be positive",
				},
			),
			code: codes.InvalidArgument,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := domainerror.ToGRPC(tt.err)

			if status.Code(got) != tt.code {
				t.Errorf(
					"code = %v, want %v",
					status.Code(got),
					tt.code,
				)
			}

			if tt.code == codes.Internal &&
				status.Convert(got).Message() != "internal server error" {
				t.Error("unexpected internal error message")
			}
		})
	}
}

func TestToGRPC_Nil(t *testing.T) {
	if err := domainerror.ToGRPC(nil); err != nil {
		t.Fatalf("expected nil, got %v", err)
	}
}
