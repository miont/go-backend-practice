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

	var result string
	var level slog.Level

	if err == nil {
		result = "success"
		level = slog.LevelInfo
	} else if errors.Is(err, ErrTemporary) {
		result = "temporary_error"
		level = slog.LevelWarn
	} else if errors.Is(err, ErrPermanent) {
		result = "permanent_error"
		level = slog.LevelError
	} else if errors.Is(err, context.Canceled) {
		result = "canceled"
		level = slog.LevelInfo
	} else if errors.Is(err, context.DeadlineExceeded) {
		result = "timeout"
		level = slog.LevelWarn
	} else {
		result = "unknown_error"
		level = slog.LevelError
	}

	attrs := []slog.Attr{
		slog.String("request_id", RequestIDFromContext(ctx)),
		slog.String("carrier", lc.name),
		slog.Int64("duration_ms", elapsed.Milliseconds()),
		slog.String("result", result),
	}

	if result == "success" {
		attrs = append(attrs, slog.Int("price_kopecks", priceKopecks))
	}

	lc.logger.LogAttrs(ctx, level, "carrier_quote_completed", attrs...)

	return priceKopecks, err
}
