package db

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

func TestSQLTracerMetrics(t *testing.T) {
	previousProvider := otel.GetMeterProvider()

	reader := sdkmetric.NewManualReader()
	provider := sdkmetric.NewMeterProvider(
		sdkmetric.WithReader(reader),
	)

	otel.SetMeterProvider(provider)
	t.Cleanup(func() {
		otel.SetMeterProvider(previousProvider)
		_ = provider.Shutdown(context.Background())
	})

	tracer := NewSQLTracer()

	tests := []struct {
		name       string
		sql        string
		operation  string
		collection string
		err        error
		errorType  string
	}{
		{
			name:       "successful select",
			sql:        "SELECT * FROM trips WHERE id = $1",
			operation:  "SELECT",
			collection: "trips",
		},
		{
			name:       "failed insert",
			sql:        "INSERT INTO trip_status_history (trip_id) VALUES ($1)",
			operation:  "INSERT",
			collection: "trip_status_history",
			err:        errors.New("database error"),
			errorType:  "other",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := tracer.TraceQueryStart(
				context.Background(),
				nil,
				pgx.TraceQueryStartData{SQL: tt.sql},
			)

			tracer.TraceQueryEnd(
				ctx,
				nil,
				pgx.TraceQueryEndData{Err: tt.err},
			)
		})
	}

	var collected metricdata.ResourceMetrics

	if err := reader.Collect(context.Background(), &collected); err != nil {
		t.Fatal(err)
	}

	found := make(map[string]bool)

	for _, scope := range collected.ScopeMetrics {
		for _, m := range scope.Metrics {
			if m.Name != "db.client.operation.duration" {
				continue
			}

			histogram, ok := m.Data.(metricdata.Histogram[float64])
			if !ok {
				t.Fatalf("unexpected metric type: %T", m.Data)
			}

			for _, point := range histogram.DataPoints {
				attrs := point.Attributes

				op, _ := attrs.Value(attribute.Key("db.operation.name"))
				table, _ := attrs.Value(attribute.Key("db.collection.name"))
				errType, hasError := attrs.Value(attribute.Key("error.type"))

				for _, tt := range tests {
					if op.AsString() != tt.operation ||
						table.AsString() != tt.collection {
						continue
					}

					if tt.errorType == "" && hasError {
						t.Errorf("%s: unexpected error.type", tt.name)
					}

					if tt.errorType != "" &&
						(!hasError || errType.AsString() != tt.errorType) {
						t.Errorf("%s: wrong error.type", tt.name)
					}

					found[tt.name] = true
				}
			}
		}
	}

	for _, tt := range tests {
		if !found[tt.name] {
			t.Errorf("metric not found for %s", tt.name)
		}
	}
}
