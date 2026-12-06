package list

//go:generate go tool mockgen -source contract.go -destination mocks_test.go -package ${GOPACKAGE}_test

import (
	"context"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	tripv1 "github.com/naastyurasova21/template/internal/generated/trip/v1"
	"github.com/naastyurasova21/template/internal/grpc/domainerror"
	"github.com/naastyurasova21/template/internal/grpc/trip/convert"
)

type Handler struct {
	usecase UseCase
}

func New(usecase UseCase) *Handler {
	return &Handler{usecase: usecase}
}

func (h *Handler) ListPositions(
	ctx context.Context,
	req *tripv1.ListPositionsRequest,
) (*tripv1.ListPositionsResponse, error) {
	id, err := uuid.Parse(req.GetTripId())
	if err != nil || id == uuid.Nil {
		return nil, status.Error(
			codes.InvalidArgument,
			"trip_id must be a non-zero UUID",
		)
	}

	positions, err := h.usecase.Execute(ctx, id)
	if err != nil {
		return nil, domainerror.ToGRPC(err)
	}

	result := make([]*tripv1.Position, 0, len(positions))

	for i := range positions {
		result = append(result, convert.ToProtoPosition(&positions[i]))
	}

	return &tripv1.ListPositionsResponse{
		Positions: result,
	}, nil
}
