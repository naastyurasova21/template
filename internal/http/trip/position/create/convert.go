package create

import (
	"github.com/naastyurasova21/template/api"
	"github.com/naastyurasova21/template/internal/model"
)

func toAPIPosition(p *model.TripPosition) api.TripPosition {
	return api.TripPosition{
		Id:     p.ID,
		TripId: p.TripID,
		Coordinates: api.Coordinates{
			Latitude:  p.Latitude,
			Longitude: p.Longitude,
		},
		RecordedAt: p.RecordedAt,
	}
}
