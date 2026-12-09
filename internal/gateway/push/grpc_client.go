package push

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	otelcodes "go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	pushv1 "github.com/naastyurasova21/template/internal/generated/push/v1"
	"github.com/naastyurasova21/template/internal/grpc/interceptor"
)

type GRPCClient struct {
	conn    *grpc.ClientConn
	client  pushRPC
	timeout time.Duration
}

func NewGRPC(addr string, timeout time.Duration) (*GRPCClient, error) {
	if strings.TrimSpace(addr) == "" {
		return nil, fmt.Errorf("push gRPC address is required")
	}

	if timeout <= 0 {
		return nil, fmt.Errorf("push timeout must be greater than 0")
	}

	clientMetrics, err := interceptor.ClientMetrics()
	if err != nil {
		return nil, fmt.Errorf("create push gRPC metrics: %w", err)
	}

	conn, err := grpc.NewClient(
		addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithUnaryInterceptor(clientMetrics),
	)
	if err != nil {
		return nil, fmt.Errorf("create push gRPC client: %w", err)
	}

	return &GRPCClient{
		conn:    conn,
		client:  pushv1.NewPushServiceClient(conn),
		timeout: timeout,
	}, nil
}

func (c *GRPCClient) RequestPosition(
	ctx context.Context,
	driverID, tripID uuid.UUID,
) error {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	ctx, span := otel.Tracer("trip-service").Start(
		ctx,
		"positions.push",
		trace.WithSpanKind(trace.SpanKindClient),
	)
	defer span.End()

	span.SetAttributes(
		attribute.String("rpc.system", "grpc"),
		attribute.String("rpc.method", pushv1.PushService_SendPush_FullMethodName),
		attribute.String("trip.id", tripID.String()),
		attribute.String("push.kind", "REQUEST_POSITION"),
	)

	carrier := propagation.MapCarrier{}
	otel.GetTextMapPropagator().Inject(ctx, carrier)

	for key, value := range carrier {
		ctx = metadata.AppendToOutgoingContext(ctx, key, value)
	}

	req := &pushv1.SendPushRequest{
		RequestId:   uuid.NewString(),
		RecipientId: driverID.String(),
		Kind:        pushv1.PushKind_PUSH_KIND_REQUEST_POSITION,
		Title:       "Position request",
		Body:        "Please send your current position",
		Data: map[string]string{
			"trip_id": tripID.String(),
		},
	}

	_, err := c.client.SendPush(ctx, req)

	span.SetAttributes(
		attribute.Int("rpc.grpc.status_code", int(status.Code(err))),
	)

	if err != nil {
		err = fmt.Errorf("send push gRPC request: %w", err)
		span.RecordError(err)
		span.SetStatus(otelcodes.Error, err.Error())

		return err
	}

	return nil
}

func (c *GRPCClient) Close() error {
	return c.conn.Close()
}
