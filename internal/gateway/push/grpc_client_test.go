package push

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	pushv1 "github.com/naastyurasova21/template/internal/generated/push/v1"
)

func TestGRPCRequestPositionSuccess(t *testing.T) {
	ctrl := gomock.NewController(t)
	rpc := NewMockpushRPC(ctrl)

	driverID := uuid.New()
	tripID := uuid.New()

	client := &GRPCClient{
		client:  rpc,
		timeout: time.Second,
	}

	rpc.EXPECT().
		SendPush(gomock.Any(), gomock.Any()).
		DoAndReturn(func(
			ctx context.Context,
			req *pushv1.SendPushRequest,
			_ ...grpc.CallOption,
		) (*pushv1.SendPushResponse, error) {
			if _, err := uuid.Parse(req.GetRequestId()); err != nil {
				t.Errorf("invalid request ID: %v", err)
			}

			if req.GetRecipientId() != driverID.String() {
				t.Errorf("unexpected recipient ID: %s", req.GetRecipientId())
			}

			if req.GetKind() != pushv1.PushKind_PUSH_KIND_REQUEST_POSITION {
				t.Errorf("unexpected push kind: %v", req.GetKind())
			}

			if req.GetData()["trip_id"] != tripID.String() {
				t.Errorf("unexpected trip ID: %s", req.GetData()["trip_id"])
			}

			if req.GetTitle() == "" {
				t.Error("expected non-empty title")
			}

			if req.GetBody() == "" {
				t.Error("expected non-empty body")
			}

			if _, ok := ctx.Deadline(); !ok {
				t.Error("expected request deadline")
			}

			return &pushv1.SendPushResponse{
				MessageId: uuid.NewString(),
			}, nil
		})

	if err := client.RequestPosition(context.Background(), driverID, tripID); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestGRPCRequestPositionErrors(t *testing.T) {
	tests := []struct {
		name string
		code codes.Code
	}{
		{name: "unavailable", code: codes.Unavailable},
		{name: "rate limited", code: codes.ResourceExhausted},
		{name: "deadline exceeded", code: codes.DeadlineExceeded},
		{name: "internal error", code: codes.Internal},
		{name: "invalid argument", code: codes.InvalidArgument},
		{name: "canceled", code: codes.Canceled},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			rpc := NewMockpushRPC(ctrl)

			client := &GRPCClient{
				client:  rpc,
				timeout: time.Second,
			}

			rpc.EXPECT().
				SendPush(gomock.Any(), gomock.Any()).
				Return(nil, status.Error(tt.code, tt.name))

			err := client.RequestPosition(
				context.Background(),
				uuid.New(),
				uuid.New(),
			)

			if status.Code(err) != tt.code {
				t.Fatalf("got %v, want %v", status.Code(err), tt.code)
			}
		})
	}
}

func TestGRPCRequestPositionTimeout(t *testing.T) {
	ctrl := gomock.NewController(t)
	rpc := NewMockpushRPC(ctrl)

	client := &GRPCClient{
		client:  rpc,
		timeout: 20 * time.Millisecond,
	}

	rpc.EXPECT().
		SendPush(gomock.Any(), gomock.Any()).
		DoAndReturn(func(
			ctx context.Context,
			_ *pushv1.SendPushRequest,
			_ ...grpc.CallOption,
		) (*pushv1.SendPushResponse, error) {
			<-ctx.Done()

			return nil, status.FromContextError(ctx.Err()).Err()
		})

	err := client.RequestPosition(
		context.Background(),
		uuid.New(),
		uuid.New(),
	)

	if status.Code(err) != codes.DeadlineExceeded {
		t.Fatalf("expected deadline exceeded, got %v", err)
	}
}

func TestGRPCRequestPositionCanceledContext(t *testing.T) {
	ctrl := gomock.NewController(t)
	rpc := NewMockpushRPC(ctrl)

	client := &GRPCClient{
		client:  rpc,
		timeout: time.Second,
	}

	rpc.EXPECT().
		SendPush(gomock.Any(), gomock.Any()).
		DoAndReturn(func(
			ctx context.Context,
			_ *pushv1.SendPushRequest,
			_ ...grpc.CallOption,
		) (*pushv1.SendPushResponse, error) {
			return nil, status.FromContextError(ctx.Err()).Err()
		})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := client.RequestPosition(ctx, uuid.New(), uuid.New())

	if status.Code(err) != codes.Canceled {
		t.Fatalf("expected canceled, got %v", err)
	}
}

func TestNewGRPCInvalidConfig(t *testing.T) {
	tests := []struct {
		name    string
		addr    string
		timeout time.Duration
	}{
		{name: "empty address", addr: "", timeout: time.Second},
		{name: "blank address", addr: " ", timeout: time.Second},
		{name: "zero timeout", addr: "localhost:9090", timeout: 0},
		{name: "negative timeout", addr: "localhost:9090", timeout: -time.Second},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewGRPC(tt.addr, tt.timeout)
			if err == nil {
				t.Fatal("expected configuration error")
			}
		})
	}
}

func TestNewGRPCAndClose(t *testing.T) {
	client, err := NewGRPC("localhost:9090", time.Second)
	if err != nil {
		t.Fatalf("create client: %v", err)
	}

	if err := client.Close(); err != nil {
		t.Fatalf("close client: %v", err)
	}
}

func TestGRPCRequestPositionPropagatesTraceContext(t *testing.T) {
	oldProvider := otel.GetTracerProvider()
	oldPropagator := otel.GetTextMapPropagator()

	provider := sdktrace.NewTracerProvider(
		sdktrace.WithSampler(sdktrace.AlwaysSample()),
	)

	otel.SetTracerProvider(provider)
	otel.SetTextMapPropagator(propagation.TraceContext{})

	t.Cleanup(func() {
		otel.SetTracerProvider(oldProvider)
		otel.SetTextMapPropagator(oldPropagator)
		_ = provider.Shutdown(context.Background())
	})

	ctrl := gomock.NewController(t)
	rpc := NewMockpushRPC(ctrl)

	client := &GRPCClient{
		client:  rpc,
		timeout: time.Second,
	}

	ctx, parent := otel.Tracer("test").Start(
		context.Background(),
		"test-parent",
	)
	defer parent.End()

	expected := parent.SpanContext()

	rpc.EXPECT().
		SendPush(gomock.Any(), gomock.Any()).
		DoAndReturn(func(
			ctx context.Context,
			_ *pushv1.SendPushRequest,
			_ ...grpc.CallOption,
		) (*pushv1.SendPushResponse, error) {
			md, ok := metadata.FromOutgoingContext(ctx)
			if !ok {
				t.Fatal("expected outgoing metadata")
			}

			values := md.Get("traceparent")
			if len(values) != 1 {
				t.Fatal("expected one traceparent value")
			}

			carrier := propagation.MapCarrier{
				"traceparent": values[0],
			}

			extracted := propagation.TraceContext{}.Extract(
				context.Background(),
				carrier,
			)

			got := trace.SpanContextFromContext(extracted)

			if !got.IsValid() {
				t.Fatal("received invalid trace context")
			}

			if got.TraceID() != expected.TraceID() {
				t.Errorf(
					"trace ID: got %s, want %s",
					got.TraceID(),
					expected.TraceID(),
				)
			}

			if got.SpanID() == expected.SpanID() {
				t.Error("push request should use a child span")
			}

			return &pushv1.SendPushResponse{
				MessageId: uuid.NewString(),
			}, nil
		})

	if err := client.RequestPosition(ctx, uuid.New(), uuid.New()); err != nil {
		t.Fatalf("request position: %v", err)
	}
}
