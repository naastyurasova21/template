package db

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/exaring/otelpgx"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	metricnoop "go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/trace"
)

type sqlTraceKey struct{}

type sqlTraceData struct {
	start      time.Time
	operation  string
	collection string
}

type SQLTracer struct {
	*otelpgx.Tracer
	duration metric.Float64Histogram
}

func NewSQLTracer() *SQLTracer {
	meter := otel.Meter("trip-service/db")

	duration, err := meter.Float64Histogram(
		"db.client.operation.duration",
		metric.WithUnit("s"),
		metric.WithDescription("Duration of database operations"),
		metric.WithExplicitBucketBoundaries(
			0.001, 0.005, 0.01, 0.05,
			0.1, 0.5, 1, 5, 10,
		),
	)
	if err != nil {
		otel.Handle(err)
	}

	return &SQLTracer{
		Tracer: otelpgx.NewTracer(
			otelpgx.WithMeterProvider(metricnoop.NewMeterProvider()),
			otelpgx.WithMetricOperationName(otelpgx.SQLOperationName),
		),
		duration: duration,
	}
}

var collectionPattern = regexp.MustCompile(
	`(?i)\b(?:FROM|INTO|UPDATE|JOIN)\s+([a-zA-Z_][a-zA-Z0-9_.]*)`,
)

func sqlCollection(sql string) string {
	match := collectionPattern.FindStringSubmatch(sql)
	if len(match) < 2 {
		return "unknown"
	}

	parts := strings.Split(match[1], ".")
	return parts[len(parts)-1]
}

func (t *SQLTracer) TraceQueryStart(
	ctx context.Context,
	conn *pgx.Conn,
	data pgx.TraceQueryStartData,
) context.Context {
	ctx = t.Tracer.TraceQueryStart(ctx, conn, data)

	operation := otelpgx.SQLOperationName(ctx, data.SQL)
	collection := sqlCollection(data.SQL)

	span := trace.SpanFromContext(ctx)
	span.SetAttributes(
		attribute.String("db.operation.name", operation),
		attribute.String("db.collection.name", collection),
	)

	return context.WithValue(ctx, sqlTraceKey{}, sqlTraceData{
		start:      time.Now(),
		operation:  operation,
		collection: collection,
	})
}

func (t *SQLTracer) TraceQueryEnd(
	ctx context.Context,
	conn *pgx.Conn,
	data pgx.TraceQueryEndData,
) {
	if state, ok := ctx.Value(sqlTraceKey{}).(sqlTraceData); ok && t.duration != nil {
		attrs := []attribute.KeyValue{
			attribute.String("db.operation.name", state.operation),
			attribute.String("db.collection.name", state.collection),
		}

		if data.Err != nil {
			var pgErr *pgconn.PgError
			if errors.As(data.Err, &pgErr) {
				attrs = append(attrs, attribute.String("error.type", pgErr.Code))
			} else {
				attrs = append(attrs, attribute.String("error.type", "other"))
			}
		}

		t.duration.Record(
			ctx,
			time.Since(state.start).Seconds(),
			metric.WithAttributes(attrs...),
		)
	}
	if data.Err != nil {
		errorType := "other"

		var pgErr *pgconn.PgError
		if errors.As(data.Err, &pgErr) {
			errorType = pgErr.Code
		}

		span := trace.SpanFromContext(ctx)
		span.SetAttributes(
			attribute.String("error.type", errorType),
		)
		span.SetStatus(codes.Error, data.Err.Error())
	}

	t.Tracer.TraceQueryEnd(ctx, conn, data)
}
