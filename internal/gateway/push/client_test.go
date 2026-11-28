package push

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestRequestPositionSuccess(t *testing.T) {
	driverID := uuid.New()
	tripID := uuid.New()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method: got %s, want POST", r.Method)
		}

		if r.URL.Path != "/api/v1/push" {
			t.Errorf("path: got %s", r.URL.Path)
		}

		if got := r.Header.Get("Content-Type"); got != "application/json" {
			t.Errorf("content type: got %s", got)
		}

		var payload pushRequest
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decode request: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}

		if _, err := uuid.Parse(payload.RequestID); err != nil {
			t.Errorf("invalid request ID: %v", err)
		}

		if payload.RecipientID != driverID {
			t.Errorf("recipient ID: got %s, want %s", payload.RecipientID, driverID)
		}

		if payload.Kind != "REQUEST_POSITION" {
			t.Errorf("kind: got %s", payload.Kind)
		}

		if payload.Data["trip_id"] != tripID.String() {
			t.Errorf("trip ID: got %s", payload.Data["trip_id"])
		}

		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()

	client, err := New(server.URL, time.Second)
	if err != nil {
		t.Fatalf("create client: %v", err)
	}

	if err := client.RequestPosition(context.Background(), driverID, tripID); err != nil {
		t.Fatalf("request position: %v", err)
	}
}

func TestRequestPositionHTTPError(t *testing.T) {
	tests := []struct {
		name   string
		status int
	}{
		{
			name:   "bad request",
			status: http.StatusBadRequest,
		},
		{
			name:   "rate limited",
			status: http.StatusTooManyRequests,
		},
		{
			name:   "service unavailable",
			status: http.StatusServiceUnavailable,
		},
		{
			name:   "internal server error",
			status: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.status)
			}))
			defer server.Close()

			client, err := New(server.URL, time.Second)
			if err != nil {
				t.Fatalf("create client: %v", err)
			}

			err = client.RequestPosition(
				context.Background(),
				uuid.New(),
				uuid.New(),
			)

			if err == nil {
				t.Fatalf("expected error for status %d", tt.status)
			}
		})
	}
}

func TestRequestPositionTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(100 * time.Millisecond)
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()

	client, err := New(server.URL, 20*time.Millisecond)
	if err != nil {
		t.Fatalf("create client: %v", err)
	}

	err = client.RequestPosition(
		context.Background(),
		uuid.New(),
		uuid.New(),
	)

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected deadline exceeded, got %v", err)
	}
}

func TestRequestPositionCanceledContext(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()

	client, err := New(server.URL, time.Second)
	if err != nil {
		t.Fatalf("create client: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err = client.RequestPosition(ctx, uuid.New(), uuid.New())

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context canceled, got %v", err)
	}
}

func TestNewInvalidConfig(t *testing.T) {
	tests := []struct {
		name    string
		url     string
		timeout time.Duration
	}{
		{
			name:    "empty URL",
			url:     "",
			timeout: time.Second,
		},
		{
			name:    "invalid scheme",
			url:     "ftp://localhost:8090",
			timeout: time.Second,
		},
		{
			name:    "missing host",
			url:     "http://",
			timeout: time.Second,
		},
		{
			name:    "zero timeout",
			url:     "http://localhost:8090",
			timeout: 0,
		},
		{
			name:    "negative timeout",
			url:     "http://localhost:8090",
			timeout: -time.Second,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := New(tt.url, tt.timeout)
			if err == nil {
				t.Fatal("expected configuration error")
			}
		})
	}
}
