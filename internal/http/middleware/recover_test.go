package middleware_test

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	appmiddleware "github.com/naastyurasova21/template/internal/http/middleware"
)

func TestRecover_Panic(t *testing.T) {
	var logs bytes.Buffer

	logger := slog.New(slog.NewJSONHandler(&logs, nil))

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
	rr := httptest.NewRecorder()

	wrapped.ServeHTTP(rr, req)

	if rr.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rr.Code)
	}

	if got := rr.Header().Get("Content-Type"); got != "application/problem+json" {
		t.Errorf("Content-Type = %q", got)
	}

	if !strings.Contains(logs.String(), "panic recovered") {
		t.Error("missing panic recovery log")
	}

	if !strings.Contains(logs.String(), "request handled") {
		t.Error("missing final request log")
	}

	if !strings.Contains(logs.String(), `"status":500`) {
		t.Error("request log does not contain status 500")
	}
}
