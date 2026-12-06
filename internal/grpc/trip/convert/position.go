package convert

import (
	tripv1 "github.com/naastyurasova21/template/internal/generated/trip/v1"
	"github.com/naastyurasova21/template/internal/model"
)

func ToProtoPosition(p *model.TripPosition) *tripv1.Position {
	if p == nil {
		return nil
	}

	return &tripv1.Position{
		Id:     p.ID,
		TripId: p.TripID.String(),
		Coordinates: &tripv1.Coordinates{
			Latitude:  p.Latitude,
			Longitude: p.Longitude,
		},
		RecordedAt: toTimestamp(p.RecordedAt),
	}
}
