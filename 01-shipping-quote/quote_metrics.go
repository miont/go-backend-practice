package main

import (
	"context"
	"encoding/json"
	"net/http"
)

// QuoteSnapshot содержит накопленные итоги завершённых операций и текущую нагрузку.
type QuoteSnapshot struct {
	Completed uint64 `json:"completed"`
	Failed    uint64 `json:"failed"`
	Attempts  uint64 `json:"attempts"`
	Retries   uint64 `json:"retries"`
	InFlight  uint64 `json:"in_flight"`
	// Накопительные границы 50 мс, 100 мс, 300 мс и +Inf.
	Latency [4]uint64 `json:"latency_buckets"`
}

type QuoteMetrics struct {
	// TODO: добавьте состояние и синхронизацию. Нулевое значение должно работать.
}

func (m *QuoteMetrics) Snapshot() QuoteSnapshot {
	// TODO: вернуть согласованный снимок.
	return QuoteSnapshot{}
}

// ServeHTTP уже готов. Подключать маршрут в main.go не требуется.
func (m *QuoteMetrics) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(m.Snapshot())
}

// Адаптер для обёртывания отдельной попытки.
type quoteAttempt func(context.Context, string, int) (int, error)

func (f quoteAttempt) Quote(ctx context.Context, zone string, grams int) (int, error) {
	return f(ctx, zone, grams)
}

func NewMeteredCarrier(base Carrier, cfg RetryConfig, m *QuoteMetrics) Carrier {
	// TODO: добавьте измерения, сохранив поведение RetryCarrier.
	return NewRetryCarrier(base, cfg)
}
