package middleware_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"go.opentelemetry.io/otel"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	appmiddleware "github.com/naastyurasova21/template/internal/http/middleware"
)

func TestActiveRequestsAfterPanic(t *testing.T) {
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

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	handler := http.HandlerFunc(func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		panic("test panic")
	})

	wrapped := appmiddleware.Metrics()(
		appmiddleware.Recover(logger)(handler),
	)

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	rec := httptest.NewRecorder()

	wrapped.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}

	var result metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &result); err != nil {
		t.Fatal(err)
	}

	found := false

	for _, scope := range result.ScopeMetrics {
		for _, m := range scope.Metrics {
			if m.Name != "http.server.active_requests" {
				continue
			}

			sum, ok := m.Data.(metricdata.Sum[int64])
			if !ok {
				t.Fatalf("unexpected metric type: %T", m.Data)
			}

			for _, point := range sum.DataPoints {
				found = true

				if point.Value != 0 {
					t.Errorf(
						"active_requests = %d, want 0",
						point.Value,
					)
				}
			}
		}
	}

	if !found {
		t.Error("http.server.active_requests metric not found")
	}
}
