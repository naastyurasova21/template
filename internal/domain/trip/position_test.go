package trip

import (
	"math"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestNewPosition(t *testing.T) {
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	tripID := uuid.New()

	tests := []struct {
		name       string
		tripID     uuid.UUID
		latitude   float64
		longitude  float64
		recordedAt time.Time
		wantErr    bool
	}{
		{
			name:       "valid position",
			tripID:     tripID,
			latitude:   59.9343,
			longitude:  30.3351,
			recordedAt: now,
		},
		{
			name:       "invalid latitude",
			tripID:     tripID,
			latitude:   91,
			longitude:  30,
			recordedAt: now,
			wantErr:    true,
		},
		{
			name:       "invalid longitude",
			tripID:     tripID,
			latitude:   59,
			longitude:  181,
			recordedAt: now,
			wantErr:    true,
		},
		{
			name:       "empty trip ID",
			tripID:     uuid.Nil,
			latitude:   59,
			longitude:  30,
			recordedAt: now,
			wantErr:    true,
		},
		{
			name:      "missing recorded at",
			tripID:    tripID,
			latitude:  59,
			longitude: 30,
			wantErr:   true,
		},
		{
			name:       "future position",
			tripID:     tripID,
			latitude:   59,
			longitude:  30,
			recordedAt: now.Add(2 * time.Minute),
			wantErr:    true,
		},
		{
			name:       "future within tolerance",
			tripID:     tripID,
			latitude:   59,
			longitude:  30,
			recordedAt: now.Add(time.Minute),
		},
		{
			name:       "old position allowed",
			tripID:     tripID,
			latitude:   59,
			longitude:  30,
			recordedAt: now.Add(-time.Hour),
		},
		{
			name:       "NaN latitude",
			tripID:     tripID,
			latitude:   math.NaN(),
			longitude:  30,
			recordedAt: now,
			wantErr:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			position, err := NewPosition(
				tt.tripID,
				tt.latitude,
				tt.longitude,
				tt.recordedAt,
				now,
			)

			if (err != nil) != tt.wantErr {
				t.Fatalf("NewPosition() error = %v, wantErr = %v", err, tt.wantErr)
			}

			if !tt.wantErr {
				if position == nil {
					t.Fatal("expected position, got nil")
				}
				if !position.CreatedAt.Equal(now) {
					t.Errorf("CreatedAt = %v, want %v", position.CreatedAt, now)
				}
			}
		})
	}
}
