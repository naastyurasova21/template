package interceptor_test

import (
	"context"
	"testing"

	"go.opentelemetry.io/otel"
	otelcodes "go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/naastyurasova21/template/internal/grpc/interceptor"
)

func TestTracing(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(
		sdktrace.WithSpanProcessor(recorder),
	)

	previous := otel.GetTracerProvider()
	otel.SetTracerProvider(provider)

	t.Cleanup(func() {
		otel.SetTracerProvider(previous)
		_ = provider.Shutdown(context.Background())
	})

	info := &grpc.UnaryServerInfo{FullMethod: testMethod}
	middleware := interceptor.Tracing()

	tests := []struct {
		name string
		code codes.Code
	}{
		{name: "success", code: codes.OK},
		{name: "error", code: codes.Internal},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := len(recorder.Ended())

			_, err := middleware(
				context.Background(),
				nil,
				info,
				func(ctx context.Context, req any) (any, error) {
					if !trace.SpanFromContext(ctx).SpanContext().IsValid() {
						t.Error("expected valid span context")
					}

					return nil, status.Error(tt.code, "test")
				},
			)

			if status.Code(err) != tt.code {
				t.Errorf("unexpected code: %v", status.Code(err))
			}

			spans := recorder.Ended()
			if len(spans) != before+1 {
				t.Fatal("expected one finished span")
			}

			span := spans[before]

			if span.Name() != testMethod {
				t.Errorf("unexpected span name: %s", span.Name())
			}

			if span.SpanKind() != trace.SpanKindServer {
				t.Error("expected server span")
			}

			if tt.code != codes.OK &&
				span.Status().Code != otelcodes.Error {
				t.Error("expected error span status")
			}

			found := false

			for _, attr := range span.Attributes() {
				if string(attr.Key) == "rpc.grpc.status_code" {
					found = true

					if attr.Value.AsInt64() != int64(tt.code) {
						t.Error("unexpected span status attribute")
					}
				}
			}

			if !found {
				t.Error("missing gRPC status attribute")
			}
		})
	}
}

func TestMetrics(t *testing.T) {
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

	middleware, err := interceptor.Metrics()
	if err != nil {
		t.Fatalf("create metrics interceptor: %v", err)
	}

	info := &grpc.UnaryServerInfo{FullMethod: testMethod}

	for _, code := range []codes.Code{codes.OK, codes.Internal} {
		_, err := middleware(
			context.Background(),
			nil,
			info,
			func(ctx context.Context, req any) (any, error) {
				return nil, status.Error(code, "test")
			},
		)

		if status.Code(err) != code {
			t.Errorf("unexpected code: %v", status.Code(err))
		}
	}

	var collected metricdata.ResourceMetrics

	if err := reader.Collect(context.Background(), &collected); err != nil {
		t.Fatalf("collect metrics: %v", err)
	}

	found := false
	results := make(map[int64]uint64)

	for _, scope := range collected.ScopeMetrics {
		for _, m := range scope.Metrics {
			if m.Name != "rpc.server.duration" {
				continue
			}

			found = true

			histogram, ok := m.Data.(metricdata.Histogram[float64])
			if !ok {
				t.Fatal("expected histogram")
			}

			for _, point := range histogram.DataPoints {
				method, ok := point.Attributes.Value("rpc.method")
				if !ok || method.AsString() != testMethod {
					t.Error("unexpected method attribute")
				}

				code, ok := point.Attributes.Value("rpc.grpc.status_code")
				if !ok {
					t.Error("missing status code attribute")
					continue
				}

				results[code.AsInt64()] += point.Count

				if point.Sum < 0 {
					t.Error("duration must not be negative")
				}
			}
		}
	}

	if !found {
		t.Fatal("rpc.server.duration metric not found")
	}

	if results[int64(codes.OK)] != 1 {
		t.Error("expected one successful request")
	}

	if results[int64(codes.Internal)] != 1 {
		t.Error("expected one failed request")
	}
}

func TestClientMetrics(t *testing.T) {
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

	middleware, err := interceptor.ClientMetrics()
	if err != nil {
		t.Fatalf("create client metrics interceptor: %v", err)
	}

	method := "/tripgo.push.v1.PushService/SendPush"

	expectedCodes := []codes.Code{
		codes.OK,
		codes.Unavailable,
		codes.DeadlineExceeded,
		codes.ResourceExhausted,
	}

	for _, code := range expectedCodes {
		err := middleware(
			context.Background(),
			method,
			nil,
			nil,
			nil,
			func(
				_ context.Context,
				_ string,
				_, _ any,
				_ *grpc.ClientConn,
				_ ...grpc.CallOption,
			) error {
				return status.Error(code, "test")
			},
		)

		if status.Code(err) != code {
			t.Errorf("got code %v, want %v", status.Code(err), code)
		}
	}

	var collected metricdata.ResourceMetrics

	if err := reader.Collect(context.Background(), &collected); err != nil {
		t.Fatalf("collect metrics: %v", err)
	}

	found := false
	results := make(map[int64]uint64)

	for _, scope := range collected.ScopeMetrics {
		for _, m := range scope.Metrics {
			if m.Name != "rpc.client.duration" {
				continue
			}

			found = true

			if m.Unit != "s" {
				t.Errorf("unexpected metric unit: %s", m.Unit)
			}

			histogram, ok := m.Data.(metricdata.Histogram[float64])
			if !ok {
				t.Fatal("expected histogram")
			}

			for _, point := range histogram.DataPoints {
				rpcMethod, ok := point.Attributes.Value("rpc.method")
				if !ok || rpcMethod.AsString() != method {
					t.Error("unexpected method attribute")
				}

				code, ok := point.Attributes.Value("rpc.grpc.status_code")
				if !ok {
					t.Error("missing status code attribute")
					continue
				}

				results[code.AsInt64()] += point.Count

				if point.Sum <= 0 {
					t.Error("duration must be positive")
				}
			}
		}
	}

	if !found {
		t.Fatal("rpc.client.duration metric not found")
	}

	for _, code := range expectedCodes {
		if results[int64(code)] != 1 {
			t.Errorf("expected one recorded request for code %v", code)
		}
	}
}

func TestTracing_ExtractIncomingContext(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(
		sdktrace.WithSpanProcessor(recorder),
	)

	previousProvider := otel.GetTracerProvider()
	previousPropagator := otel.GetTextMapPropagator()

	otel.SetTracerProvider(provider)
	otel.SetTextMapPropagator(propagation.TraceContext{})

	t.Cleanup(func() {
		otel.SetTracerProvider(previousProvider)
		otel.SetTextMapPropagator(previousPropagator)
		_ = provider.Shutdown(context.Background())
	})

	parentCtx, parentSpan := provider.Tracer("test-client").Start(
		context.Background(),
		"client.request",
	)
	defer parentSpan.End()

	parent := parentSpan.SpanContext()

	carrier := propagation.MapCarrier{}
	otel.GetTextMapPropagator().Inject(parentCtx, carrier)

	md := metadata.MD{}

	for key, value := range carrier {
		md.Set(key, value)
	}

	ctx := metadata.NewIncomingContext(context.Background(), md)

	middleware := interceptor.Tracing()
	info := &grpc.UnaryServerInfo{FullMethod: testMethod}

	_, err := middleware(
		ctx,
		nil,
		info,
		func(ctx context.Context, _ any) (any, error) {
			current := trace.SpanFromContext(ctx).SpanContext()

			if current.TraceID() != parent.TraceID() {
				t.Error("trace ID was not preserved")
			}

			if current.SpanID() == parent.SpanID() {
				t.Error("server must create its own span")
			}

			return nil, nil
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	spans := recorder.Ended()

	if len(spans) != 1 {
		t.Fatalf("got %d finished spans, want 1", len(spans))
	}

	span := spans[0]

	if span.SpanContext().TraceID() != parent.TraceID() {
		t.Error("unexpected trace ID")
	}

	if span.Parent().SpanID() != parent.SpanID() {
		t.Error("unexpected parent span ID")
	}

	if !span.Parent().IsRemote() {
		t.Error("expected remote parent span")
	}

	if span.SpanKind() != trace.SpanKindServer {
		t.Error("expected server span")
	}
}
