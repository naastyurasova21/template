package finish

import (
	"github.com/naastyurasova21/template/internal/domain/trip"
	"github.com/naastyurasova21/template/internal/model"
)

func modelToDomain(m *model.Trip) *trip.Trip {
	return &trip.Trip{
		ID:             m.ID,
		UserID:         m.UserID,
		DriverID:       m.DriverID,
		StartLatitude:  m.StartLatitude,
		StartLongitude: m.StartLongitude,
		EndLatitude:    m.EndLatitude,
		EndLongitude:   m.EndLongitude,
		Price:          m.Price,
		Status:         trip.Status(m.Status),
		StartedAt:      m.StartedAt,
		FinishedAt:     m.FinishedAt,
		LastPositionAt: m.LastPositionAt,
		CreatedAt:      m.CreatedAt,
		UpdatedAt:      m.UpdatedAt,
	}
}

func domainToModel(t *trip.Trip) model.Trip {
	return model.Trip{
		ID:             t.ID,
		UserID:         t.UserID,
		DriverID:       t.DriverID,
		StartLatitude:  t.StartLatitude,
		StartLongitude: t.StartLongitude,
		EndLatitude:    t.EndLatitude,
		EndLongitude:   t.EndLongitude,
		Price:          t.Price,
		Status:         string(t.Status),
		StartedAt:      t.StartedAt,
		FinishedAt:     t.FinishedAt,
		LastPositionAt: t.LastPositionAt,
		CreatedAt:      t.CreatedAt,
		UpdatedAt:      t.UpdatedAt,
	}
}
