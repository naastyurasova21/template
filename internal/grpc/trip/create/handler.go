package create

//go:generate go tool mockgen -source contract.go -destination mocks_test.go -package ${GOPACKAGE}_test

import (
	"context"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	tripv1 "github.com/naastyurasova21/template/internal/generated/trip/v1"
	"github.com/naastyurasova21/template/internal/grpc/domainerror"
	"github.com/naastyurasova21/template/internal/grpc/trip/convert"
	createUC "github.com/naastyurasova21/template/internal/usecase/trip/create"
)

type Handler struct {
	usecase UseCase
}

func New(usecase UseCase) *Handler {
	return &Handler{usecase: usecase}
}

func (h *Handler) CreateTrip(
	ctx context.Context,
	req *tripv1.CreateTripRequest,
) (*tripv1.Trip, error) {
	userID, err := uuid.Parse(req.GetUserId())
	if err != nil || userID == uuid.Nil {
		return nil, status.Error(
			codes.InvalidArgument,
			"user_id must be a non-zero UUID",
		)
	}

	driverID, err := uuid.Parse(req.GetDriverId())
	if err != nil || driverID == uuid.Nil {
		return nil, status.Error(
			codes.InvalidArgument,
			"driver_id must be a non-zero UUID",
		)
	}

	if req.GetStartPoint() == nil {
		return nil, status.Error(
			codes.InvalidArgument,
			"start_point is required",
		)
	}

	if req.GetEndPoint() == nil {
		return nil, status.Error(
			codes.InvalidArgument,
			"end_point is required",
		)
	}

	t, err := h.usecase.Execute(ctx, createUC.Input{
		UserID:   userID,
		DriverID: driverID,
		StartLat: req.GetStartPoint().GetLatitude(),
		StartLon: req.GetStartPoint().GetLongitude(),
		EndLat:   req.GetEndPoint().GetLatitude(),
		EndLon:   req.GetEndPoint().GetLongitude(),
		Price:    req.GetPrice(),
	})
	if err != nil {
		return nil, domainerror.ToGRPC(err)
	}

	return convert.ToProtoTrip(t), nil
}
