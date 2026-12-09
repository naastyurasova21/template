package telemetry

import (
	"context"
	"errors"
	"testing"

	"go.opentelemetry.io/otel"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.uber.org/mock/gomock"

	"github.com/naastyurasova21/template/internal/model/events"
)

const testEventsTopic = "trip.events.v1"

func TestMeasuredEventPublisher(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	provider := sdkmetric.NewMeterProvider(
		sdkmetric.WithReader(reader),
	)

	previous := otel.GetMeterProvider()
	otel.SetMeterProvider(provider)

	t.Cleanup(func() {
		otel.SetMeterProvider(previous)
		_ = provider.Shutdown(context.Background())
	})

	metrics, err := NewMetrics()
	if err != nil {
		t.Fatal(err)
	}

	ctrl := gomock.NewController(t)
	publisher := NewMockEventPublisher(ctrl)

	measured := NewMeasuredEventPublisher(
		publisher,
		metrics,
		testEventsTopic,
	)

	event := events.TripCompletedEvent{
		EventType: events.TripCompletedEventType,
	}

	expectedErr := errors.New("broker unavailable")

	gomock.InOrder(
		publisher.EXPECT().
			PublishTripCompleted(gomock.Any(), event).
			Return(nil),
		publisher.EXPECT().
			PublishTripCompleted(gomock.Any(), event).
			Return(expectedErr),
	)

	ctx := context.Background()

	if err := measured.PublishTripCompleted(ctx, event); err != nil {
		t.Fatal(err)
	}

	if err := measured.PublishTripCompleted(ctx, event); !errors.Is(err, expectedErr) {
		t.Errorf("expected %v, got %v", expectedErr, err)
	}

	var collected metricdata.ResourceMetrics

	if err := reader.Collect(ctx, &collected); err != nil {
		t.Fatal(err)
	}

	counterFound := false
	histogramFound := false

	for _, scope := range collected.ScopeMetrics {
		for _, m := range scope.Metrics {
			switch m.Name {
			case "tripgo.events.published":
				counterFound = true
				checkPublishedCounter(t, m)

			case "messaging.publish.duration":
				histogramFound = true
				checkPublishDuration(t, m)
			}
		}
	}

	if !counterFound {
		t.Error("events published counter not found")
	}

	if !histogramFound {
		t.Error("publish duration histogram not found")
	}
}

func checkPublishedCounter(t *testing.T, m metricdata.Metrics) {
	t.Helper()

	counter, ok := m.Data.(metricdata.Sum[int64])
	if !ok {
		t.Fatal("expected int64 counter")
	}

	if !counter.IsMonotonic {
		t.Error("expected monotonic counter")
	}

	results := make(map[string]int64)

	for _, point := range counter.DataPoints {
		eventType, ok := point.Attributes.Value("event_type")
		if !ok || eventType.AsString() != events.TripCompletedEventType {
			t.Error("unexpected event_type attribute")
		}

		result, ok := point.Attributes.Value("result")
		if !ok {
			t.Error("missing result attribute")
			continue
		}

		results[result.AsString()] += point.Value
	}

	if results["ok"] != 1 {
		t.Error("expected one successful publication")
	}

	if results[resultError] != 1 {
		t.Error("expected one failed publication")
	}

	if len(results) != 2 {
		t.Error("unexpected publication results")
	}
}

func checkPublishDuration(t *testing.T, m metricdata.Metrics) {
	t.Helper()

	if m.Unit != "s" {
		t.Errorf("unexpected metric unit: %s", m.Unit)
	}

	histogram, ok := m.Data.(metricdata.Histogram[float64])
	if !ok {
		t.Fatal("expected histogram")
	}

	var count uint64

	for _, point := range histogram.DataPoints {
		topic, ok := point.Attributes.Value(
			"messaging.destination.name",
		)
		if !ok || topic.AsString() != testEventsTopic {
			t.Error("unexpected destination attribute")
		}

		count += point.Count

		if point.Sum < 0 {
			t.Error("duration must not be negative")
		}
	}

	if count != 2 {
		t.Errorf("expected two duration measurements, got %d", count)
	}
}
