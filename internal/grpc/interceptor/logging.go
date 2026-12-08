package interceptor

import (
	"context"
	"log/slog"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func Logging(logger *slog.Logger) grpc.UnaryServerInterceptor {
	return func(
		ctx context.Context,
		req any,
		info *grpc.UnaryServerInfo,
		handler grpc.UnaryHandler,
	) (any, error) {
		start := time.Now()

		resp, err := handler(ctx, req)
		code := status.Code(err)

		level := slog.LevelInfo
		if code == codes.Internal || code == codes.Unknown ||
			code == codes.Unavailable || code == codes.DataLoss {
			level = slog.LevelError
		}

		logger.Log(ctx, level, "grpc request handled",
			slog.String("method", info.FullMethod),
			slog.String("status", code.String()),
			slog.Duration("duration", time.Since(start)),
		)

		return resp, err
	}
}
