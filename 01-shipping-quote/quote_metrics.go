package main

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"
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
	data QuoteSnapshot
	mu   sync.Mutex
}

func (m *QuoteMetrics) Snapshot() QuoteSnapshot {
	// TODO: вернуть согласованный снимок.
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.data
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
	return quoteAttempt(func(ctx context.Context, zone string, grams int) (int, error) {
		// Increment inflight
		m.mu.Lock()
		m.data.InFlight++
		m.mu.Unlock()

		// Perform operation without lock
		var attempts uint64

		baseMetered := quoteAttempt(func(ctx context.Context, zone string, grams int) (int, error) {
			attempts++
			return base.Quote(ctx, zone, grams)
		})
		rc := NewRetryCarrier(baseMetered, cfg)

		start := time.Now()
		price, err := rc.Quote(ctx, zone, grams)
		elapsed := time.Since(start)

		// Update metrics
		m.mu.Lock()
		m.data.InFlight--

		m.data.Completed++
		if err != nil {
			m.data.Failed++
		}

		m.data.Attempts += attempts
		if attempts > 1 {
			m.data.Retries += attempts - 1
		}

		updateLatencyHistogram(elapsed, m.data.Latency[:])
		m.mu.Unlock()

		return price, err
	})
}

func updateLatencyHistogram(elapsed time.Duration, hist []uint64) {
	if elapsed <= 50*time.Millisecond {
		hist[0] += 1
	}
	if elapsed <= 100*time.Millisecond {
		hist[1] += 1
	}
	if elapsed <= 300*time.Millisecond {
		hist[2] += 1
	}
	hist[3] += 1
}
