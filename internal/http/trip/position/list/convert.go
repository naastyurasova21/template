package list

import (
	"github.com/naastyurasova21/template/api"
	"github.com/naastyurasova21/template/internal/model"
)

func toAPIPositions(positions []model.TripPosition) api.TripPositionsResponse {
	result := make([]api.TripPosition, 0, len(positions))

	for _, p := range positions {
		result = append(result, api.TripPosition{
			Id:     p.ID,
			TripId: p.TripID,
			Coordinates: api.Coordinates{
				Latitude:  p.Latitude,
				Longitude: p.Longitude,
			},
			RecordedAt: p.RecordedAt,
		})
	}

	return api.TripPositionsResponse{
		Positions: result,
	}
}
