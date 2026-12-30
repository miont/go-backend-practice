package main

import (
	"context"
	"errors"
	"log/slog"
	"time"
)

type LoggingCarrier struct {
	name    string
	carrier Carrier
	logger  *slog.Logger
}

func NewLoggingCarrier(name string, carrier Carrier, logger *slog.Logger) *LoggingCarrier {
	return &LoggingCarrier{name: name, carrier: carrier, logger: logger}
}

func (lc *LoggingCarrier) Quote(ctx context.Context, zone string, weightGrams int) (int, error) {
	start := time.Now()
	priceKopecks, err := lc.carrier.Quote(ctx, zone, weightGrams)
	elapsed := time.Since(start)

	result, level := classifyError(err)

	attrs := []slog.Attr{
		slog.String("request_id", RequestIDFromContext(ctx)),
		slog.String("carrier", lc.name),
		slog.Int64("duration_ms", elapsed.Milliseconds()),
		slog.String("result", result),
	}

	if err == nil {
		attrs = append(attrs,
			slog.Int("price_kopecks", priceKopecks),
		)
	}

	lc.logger.LogAttrs(ctx, level, "carrier_quote_completed", attrs...)

	return priceKopecks, err
}

func classifyError(err error) (string, slog.Level) {
	switch {
	case err == nil:
		return "success", slog.LevelInfo
	case errors.Is(err, ErrTemporary):
		return "temporary_error", slog.LevelWarn
	case errors.Is(err, ErrPermanent):
		return "permanent_error", slog.LevelError
	case errors.Is(err, context.Canceled):
		return "canceled", slog.LevelInfo
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout", slog.LevelWarn
	default:
		return "unknown_error", slog.LevelError

	}
}
