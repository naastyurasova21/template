package middleware

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/trace"
)

func Tracing() func(next http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				routeCtx := chi.RouteContext(r.Context())
				if routeCtx == nil {
					return
				}

				route := routeCtx.RoutePattern()
				if route == "" {
					return
				}

				trace.SpanFromContext(r.Context()).SetAttributes(
					attribute.String("http.route", route),
				)
			}()

			next.ServeHTTP(w, r)
		})

		return otelhttp.NewHandler(
			inner,
			"http.server.request",
			otelhttp.WithMeterProvider(noop.NewMeterProvider()),
		)
	}
}
