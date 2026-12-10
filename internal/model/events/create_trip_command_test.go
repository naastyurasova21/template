package events

import (
	"encoding/json"
	"testing"
)

const (
	fieldPrice      = "price"
	fieldStartPoint = "start_point"
	fieldEndPoint   = "end_point"
	fieldLatitude   = "latitude"
	fieldLongitude  = "longitude"
)

const validCommandJSON = `{
	"command_id": "3a7c1e55-2f90-4b6d-9a11-6d4e0f2b8c73",
	"user_id": "5cb72c04-7650-45c9-a79b-bcdba0631e0c",
	"driver_id": "8860b315-ec86-42eb-a17c-7c163d721ff5",
	"start_point": {
		"latitude": 59.9398,
		"longitude": 30.3146
	},
	"end_point": {
		"latitude": 59.9290,
		"longitude": 30.3626
	},
	"price": 1450,
	"issued_at": "2026-08-24T12:00:00Z"
}`

func TestParseCreateTripCommand_Success(t *testing.T) {
	command, err := ParseCreateTripCommand([]byte(validCommandJSON))
	if err != nil {
		t.Fatal(err)
	}

	if command.CommandID.String() != "3a7c1e55-2f90-4b6d-9a11-6d4e0f2b8c73" {
		t.Error("unexpected command ID")
	}

	if *command.Price != 1450 {
		t.Error("unexpected price")
	}

	if *command.StartPoint.Latitude != 59.9398 {
		t.Error("unexpected start latitude")
	}

	if *command.EndPoint.Longitude != 30.3626 {
		t.Error("unexpected end longitude")
	}

	if command.IssuedAt.IsZero() {
		t.Error("unexpected issued_at")
	}
}

func TestParseCreateTripCommand_ValidVariants(t *testing.T) {
	tests := []struct {
		name  string
		field string
		value any
	}{
		{
			name:  "zero price",
			field: fieldPrice,
			value: 0,
		},
		{
			name:  "zero coordinates",
			field: fieldStartPoint,
			value: map[string]any{
				fieldLatitude:  0,
				fieldLongitude: 0,
			},
		},
		{
			name:  "unknown field",
			field: "additional_field",
			value: "additional value",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := modifiedCommandJSON(t, tt.field, tt.value)

			if _, err := ParseCreateTripCommand(data); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestParseCreateTripCommand_InvalidFields(t *testing.T) {
	tests := []struct {
		name  string
		field string
		value any
	}{
		{
			name:  "missing command id",
			field: "command_id",
		},
		{
			name:  "invalid command id",
			field: "command_id",
			value: "invalid-uuid",
		},
		{
			name:  "missing user id",
			field: "user_id",
		},
		{
			name:  "missing driver id",
			field: "driver_id",
		},
		{
			name:  "missing issued at",
			field: "issued_at",
		},
		{
			name:  "invalid issued at",
			field: "issued_at",
			value: "invalid-time",
		},
		{
			name:  "missing price",
			field: fieldPrice,
		},
		{
			name:  "negative price",
			field: fieldPrice,
			value: -100,
		},
		{
			name:  "fractional price",
			field: fieldPrice,
			value: 15.5,
		},
		{
			name:  "missing start point",
			field: fieldStartPoint,
		},
		{
			name:  "missing end point",
			field: fieldEndPoint,
		},
		{
			name:  "missing latitude",
			field: fieldStartPoint,
			value: map[string]any{
				fieldLongitude: 30,
			},
		},
		{
			name:  "missing longitude",
			field: fieldEndPoint,
			value: map[string]any{
				fieldLatitude: 59,
			},
		},
		{
			name:  "invalid latitude",
			field: fieldStartPoint,
			value: map[string]any{
				fieldLatitude:  91,
				fieldLongitude: 30,
			},
		},
		{
			name:  "invalid longitude",
			field: fieldEndPoint,
			value: map[string]any{
				fieldLatitude:  59,
				fieldLongitude: 181,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := modifiedCommandJSON(t, tt.field, tt.value)

			if _, err := ParseCreateTripCommand(data); err == nil {
				t.Error("expected validation error")
			}
		})
	}
}

func TestParseCreateTripCommand_InvalidJSON(t *testing.T) {
	tests := []string{
		"",
		"{",
		"null",
		"[]",
		"{}",
		"invalid json",
		validCommandJSON + "{}",
	}

	for _, data := range tests {
		if _, err := ParseCreateTripCommand([]byte(data)); err == nil {
			t.Errorf("expected error for %q", data)
		}
	}
}

func modifiedCommandJSON(
	t *testing.T,
	field string,
	value any,
) []byte {
	t.Helper()

	var raw map[string]any

	if err := json.Unmarshal([]byte(validCommandJSON), &raw); err != nil {
		t.Fatal(err)
	}

	if value == nil {
		delete(raw, field)
	} else {
		raw[field] = value
	}

	data, err := json.Marshal(raw)
	if err != nil {
		t.Fatal(err)
	}

	return data
}
