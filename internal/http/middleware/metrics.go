package middleware

import (
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

func Metrics() func(next http.Handler) http.Handler {
	meter := otel.Meter("trip-service")

	durationHist, _ := meter.Float64Histogram(
		"http.server.request.duration",
		metric.WithUnit("s"),
		metric.WithDescription("Duration of HTTP server requests"),
	)

	activeRequests, _ := meter.Int64UpDownCounter(
		"http.server.active_requests",
		metric.WithUnit("{request}"),
		metric.WithDescription("Number of active HTTP server requests"),
	)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()

			route := "unknown"

			if routeCtx := chi.RouteContext(r.Context()); routeCtx != nil && routeCtx.Routes != nil {
				matchCtx := chi.NewRouteContext()

				if routeCtx.Routes.Match(matchCtx, r.Method, r.URL.Path) {
					if pattern := matchCtx.RoutePattern(); pattern != "" {
						route = pattern
					}
				}
			}

			activeAttrs := []attribute.KeyValue{
				attribute.String("http.request.method", r.Method),
				attribute.String("http.route", route),
			}
			activeRequests.Add(
				r.Context(),
				1,
				metric.WithAttributes(activeAttrs...),
			)

			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)

			defer func() {
				p := recover()

				activeRequests.Add(
					r.Context(),
					-1,
					metric.WithAttributes(activeAttrs...),
				)

				route := chi.RouteContext(r.Context()).RoutePattern()
				if route == "" {
					route = "unknown"
				}

				status := ww.Status()
				if p != nil {
					status = http.StatusInternalServerError
				}

				histAttrs := []attribute.KeyValue{
					attribute.String("http.request.method", r.Method),
					attribute.String("http.route", route),
					attribute.String(
						"http.response.status_code",
						strconv.Itoa(status),
					),
				}

				durationHist.Record(
					r.Context(),
					time.Since(start).Seconds(),
					metric.WithAttributes(histAttrs...),
				)

				if p != nil {
					panic(p)
				}
			}()

			next.ServeHTTP(ww, r)
		})
	}
}
