package middleware_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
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

	wrapped := appmiddleware.Recover(logger)(
		appmiddleware.Tracing()(
			appmiddleware.Logging(logger)(
				appmiddleware.Metrics()(handler),
			),
		),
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

func TestActiveRequestsRouteAttribute(t *testing.T) {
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

	router := chi.NewRouter()
	router.Use(
		appmiddleware.Recover(logger),
		appmiddleware.Tracing(),
		appmiddleware.Logging(logger),
		appmiddleware.Metrics(),
	)

	router.Get("/api/v1/trips/{tripId}", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	req := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/trips/123e4567-e89b-12d3-a456-426614174000",
		nil,
	)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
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
				value, ok := point.Attributes.Value("http.route")
				if !ok {
					t.Error("http.route attribute missing")
					continue
				}

				if value.AsString() != "/api/v1/trips/{tripId}" {
					t.Errorf(
						"http.route = %q, want route template",
						value.AsString(),
					)
				}

				if point.Value != 0 {
					t.Errorf("active_requests = %d, want 0", point.Value)
				}

				found = true
			}
		}
	}

	if !found {
		t.Error("http.server.active_requests metric not found")
	}
}
