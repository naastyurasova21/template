package interceptor_test

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/naastyurasova21/template/internal/grpc/interceptor"
)

const testMethod = "/trip/GetTrip"

func TestRecover_Success(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil))

	got, err := interceptor.Recover(logger)(
		context.Background(),
		"request",
		&grpc.UnaryServerInfo{FullMethod: testMethod},
		func(ctx context.Context, req any) (any, error) {
			return "response", nil
		},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if got != "response" {
		t.Errorf("unexpected response: %v", got)
	}
}

func TestRecover_Panic(t *testing.T) {
	var logs bytes.Buffer

	logger := slog.New(slog.NewJSONHandler(&logs, nil))

	got, err := interceptor.Recover(logger)(
		context.Background(),
		nil,
		&grpc.UnaryServerInfo{FullMethod: testMethod},
		func(ctx context.Context, req any) (any, error) {
			panic("test panic")
		},
	)

	if status.Code(err) != codes.Internal {
		t.Errorf("unexpected code: %v", status.Code(err))
	}

	if got != nil {
		t.Error("expected nil response")
	}

	if !strings.Contains(logs.String(), "panic recovered") {
		t.Error("expected panic log")
	}

	if !strings.Contains(logs.String(), "stack") {
		t.Error("expected stack trace")
	}
}

func TestLogging(t *testing.T) {
	tests := []struct {
		name  string
		code  codes.Code
		level string
	}{
		{
			name:  "success",
			code:  codes.OK,
			level: "INFO",
		},
		{
			name:  "invalid argument",
			code:  codes.InvalidArgument,
			level: "INFO",
		},
		{
			name:  "internal error",
			code:  codes.Internal,
			level: "ERROR",
		},
		{
			name:  "unavailable",
			code:  codes.Unavailable,
			level: "ERROR",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var logs bytes.Buffer

			logger := slog.New(slog.NewJSONHandler(&logs, nil))

			_, err := interceptor.Logging(logger)(
				context.Background(),
				nil,
				&grpc.UnaryServerInfo{
					FullMethod: testMethod,
				},
				func(ctx context.Context, req any) (any, error) {
					return nil, status.Error(tt.code, "test")
				},
			)

			if status.Code(err) != tt.code {
				t.Errorf("unexpected code: %v", status.Code(err))
			}

			output := logs.String()

			if !strings.Contains(output, tt.level) {
				t.Error("unexpected log level")
			}

			if !strings.Contains(output, tt.code.String()) {
				t.Error("expected status code in logs")
			}

			if !strings.Contains(output, testMethod) {
				t.Error("expected method in logs")
			}

			if !strings.Contains(output, "duration") {
				t.Error("expected duration in logs")
			}
		})
	}
}

func TestLoggingAfterPanic(t *testing.T) {
	var logs bytes.Buffer

	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	info := &grpc.UnaryServerInfo{
		FullMethod: testMethod,
	}

	_, err := interceptor.Logging(logger)(
		context.Background(),
		nil,
		info,
		func(ctx context.Context, req any) (any, error) {
			return interceptor.Recover(logger)(
				ctx,
				req,
				info,
				func(ctx context.Context, req any) (any, error) {
					panic("test panic")
				},
			)
		},
	)

	if status.Code(err) != codes.Internal {
		t.Errorf("unexpected code: %v", status.Code(err))
	}

	if !strings.Contains(logs.String(), "panic recovered") {
		t.Error("expected panic log")
	}

	if !strings.Contains(logs.String(), "grpc request handled") {
		t.Error("expected request log after panic")
	}
}
