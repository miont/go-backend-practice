package main

import (
	"context"
	"log/slog"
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
	// TODO: добавить журналирование одной попытки, сохранив исходный результат.
	return lc.carrier.Quote(ctx, zone, weightGrams)
}
