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
	positioncreate "github.com/naastyurasova21/template/internal/usecase/trip/position/create"
)

type Handler struct {
	usecase UseCase
}

func New(usecase UseCase) *Handler {
	return &Handler{usecase: usecase}
}

func (h *Handler) AddPosition(
	ctx context.Context,
	req *tripv1.AddPositionRequest,
) (*tripv1.Position, error) {
	id, err := uuid.Parse(req.GetTripId())
	if err != nil || id == uuid.Nil {
		return nil, status.Error(
			codes.InvalidArgument,
			"trip_id must be a non-zero UUID",
		)
	}

	if req.GetCoordinates() == nil {
		return nil, status.Error(
			codes.InvalidArgument,
			"coordinates are required",
		)
	}

	recordedAt := req.GetRecordedAt()
	if recordedAt == nil {
		return nil, status.Error(
			codes.InvalidArgument,
			"recorded_at is required",
		)
	}

	if err := recordedAt.CheckValid(); err != nil {
		return nil, status.Error(
			codes.InvalidArgument,
			"recorded_at is invalid",
		)
	}

	p, err := h.usecase.Execute(ctx, positioncreate.Input{
		TripID:     id,
		Latitude:   req.GetCoordinates().GetLatitude(),
		Longitude:  req.GetCoordinates().GetLongitude(),
		RecordedAt: recordedAt.AsTime(),
	})
	if err != nil {
		return nil, domainerror.ToGRPC(err)
	}

	return convert.ToProtoPosition(p), nil
}
