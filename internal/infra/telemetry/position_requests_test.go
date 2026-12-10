package telemetry

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

type pushRequesterStub struct {
	err   error
	calls int
}

func (s *pushRequesterStub) RequestPosition(
	_ context.Context,
	_, _ uuid.UUID,
) error {
	s.calls++
	return s.err
}

func TestMeasuredPushClient(t *testing.T) {
	tests := []struct {
		name string
		err  error
	}{
		{
			name: "success",
		},
		{
			name: "error",
			err:  errors.New("push unavailable"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			metrics, err := NewMetrics()
			if err != nil {
				t.Fatalf("create metrics: %v", err)
			}

			stub := &pushRequesterStub{err: tt.err}
			client := NewMeasuredPushClient(stub, metrics)

			err = client.RequestPosition(
				context.Background(),
				uuid.New(),
				uuid.New(),
			)

			if !errors.Is(err, tt.err) {
				t.Fatalf("unexpected error: got %v, want %v", err, tt.err)
			}

			if stub.calls != 1 {
				t.Fatalf("push calls: got %d, want 1", stub.calls)
			}
		})
	}
}
