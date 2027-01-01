package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func week6Config() RetryConfig {
	return RetryConfig{MaxAttempts: 3, InitialDelay: 100 * time.Millisecond, MaxDelay: 300 * time.Millisecond, Timeout: time.Second}
}

func week6Check(t *testing.T, m *QuoteMetrics, want QuoteSnapshot) {
	t.Helper()
	if got := m.Snapshot(); got != want {
		t.Errorf("snapshot = %+v, want %+v", got, want)
	}
}

func TestWeek6Outcomes(t *testing.T) {
	for _, tc := range []struct {
		name     string
		replies  []error
		timeout  time.Duration
		canceled bool
		wantErr  error
		want     QuoteSnapshot
	}{
		{"success", []error{nil}, 0, false, nil, QuoteSnapshot{Completed: 1, Attempts: 1, Latency: [4]uint64{1, 1, 1, 1}}},
		{"recovery", []error{fmt.Errorf("upstream: %w", ErrTemporary), ErrTemporary, nil}, 0, false, nil, QuoteSnapshot{Completed: 1, Attempts: 3, Retries: 2, Latency: [4]uint64{0, 0, 1, 1}}},
		{"permanent", []error{ErrPermanent}, 0, false, ErrPermanent, QuoteSnapshot{Completed: 1, Failed: 1, Attempts: 1, Latency: [4]uint64{1, 1, 1, 1}}},
		{"exhausted", []error{ErrTemporary, ErrTemporary, ErrTemporary}, 0, false, ErrTemporary, QuoteSnapshot{Completed: 1, Failed: 1, Attempts: 3, Retries: 2, Latency: [4]uint64{0, 0, 1, 1}}},
		{"deadline_in_backoff", []error{ErrTemporary, ErrTemporary}, 250 * time.Millisecond, false, context.DeadlineExceeded, QuoteSnapshot{Completed: 1, Failed: 1, Attempts: 2, Retries: 1, Latency: [4]uint64{0, 0, 1, 1}}},
		{"pre_canceled", nil, 0, true, context.Canceled, QuoteSnapshot{Completed: 1, Failed: 1, Latency: [4]uint64{1, 1, 1, 1}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var m QuoteMetrics
				cfg := week6Config()
				if tc.timeout > 0 {
					cfg.Timeout = tc.timeout
				}
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				if tc.canceled {
					cancel()
				}
				calls := 0
				base := quoteAttempt(func(_ context.Context, z string, g int) (int, error) {
					if z != "local" || g != 1200 {
						t.Errorf("arguments %q, %d", z, g)
					}
					i := calls
					calls++
					if i >= len(tc.replies) {
						t.Error("unexpected attempt")
						return 0, ErrPermanent
					}
					if e := tc.replies[i]; e != nil {
						return 0, e
					}
					return 18000, nil
				})
				p, err := NewMeteredCarrier(base, cfg, &m).Quote(ctx, "local", 1200)
				wantPrice := 18000
				if tc.wantErr != nil {
					wantPrice = 0
				}
				if p != wantPrice || !errors.Is(err, tc.wantErr) || calls != len(tc.replies) {
					t.Errorf("price=%d error=%v calls=%d", p, err, calls)
				}
				week6Check(t, &m, tc.want)
			})
		})
	}
}

func TestWeek6Histogram(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var m QuoteMetrics
		const ms = time.Millisecond
		var d time.Duration
		c := NewMeteredCarrier(quoteAttempt(func(context.Context, string, int) (int, error) {
			time.Sleep(d)
			return 123, nil
		}), week6Config(), &m)
		for _, delay := range []time.Duration{50 * ms, 50*ms + 1, 100 * ms, 100*ms + 1, 300 * ms, 300*ms + 1} {
			d = delay
			if p, e := c.Quote(context.Background(), "x", 1); e != nil || p != 123 {
				t.Fatalf("quote=%d,%v", p, e)
			}
		}
		week6Check(t, &m, QuoteSnapshot{Completed: 6, Attempts: 6, Latency: [4]uint64{1, 3, 5, 6}})
	})
}

func TestWeek6DuringBackoff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var m QuoteMetrics
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		c := NewMeteredCarrier(quoteAttempt(func(context.Context, string, int) (int, error) { return 0, ErrTemporary }), week6Config(), &m)
		done := make(chan error, 1)
		go func() { _, e := c.Quote(ctx, "local", 1); done <- e }()
		synctest.Wait()
		time.Sleep(60 * time.Millisecond)
		week6Check(t, &m, QuoteSnapshot{InFlight: 1})
		cancel()
		if e := <-done; !errors.Is(e, context.Canceled) {
			t.Errorf("got %v", e)
		}
		week6Check(t, &m, QuoteSnapshot{Completed: 1, Failed: 1, Attempts: 1, Latency: [4]uint64{0, 1, 1, 1}})
	})
}

func TestWeek6Concurrent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var m, other QuoteMetrics
		const n = 100
		var attempts [n]atomic.Int32
		gate := make(chan struct{})
		c := NewMeteredCarrier(quoteAttempt(func(_ context.Context, _ string, g int) (int, error) {
			<-gate
			if attempts[g-1].Add(1) == 1 {
				return 0, ErrTemporary
			}
			return g, nil
		}), week6Config(), &m)
		var wg sync.WaitGroup
		for i := 1; i <= n; i++ {
			wg.Go(func() {
				if p, e := c.Quote(context.Background(), "local", i); e != nil || p != i {
					t.Errorf("quote=%d,%v want %d", p, e, i)
				}
			})
		}
		synctest.Wait()
		week6Check(t, &m, QuoteSnapshot{InFlight: n})
		close(gate)
		synctest.Wait()
		for range n {
			wg.Go(func() {
				time.Sleep(100 * time.Millisecond)
				s := m.Snapshot()
				k := s.Completed
				if k+s.InFlight != n || s.Attempts != 2*k || s.Retries != k || s.Latency != [4]uint64{0, k, k, k} {
					t.Errorf("inconsistent read: %+v", s)
				}
			})
		}
		wg.Wait()
		week6Check(t, &m, QuoteSnapshot{Completed: n, Attempts: 2 * n, Retries: n, Latency: [4]uint64{0, n, n, n}})
		week6Check(t, &other, QuoteSnapshot{})
	})
}

func TestWeek6HTTP(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var m QuoteMetrics
		for _, e := range []error{nil, ErrPermanent} {
			c := NewMeteredCarrier(quoteAttempt(func(context.Context, string, int) (int, error) { return 0, e }), week6Config(), &m)
			_, _ = c.Quote(context.Background(), "private-zone", 123)
		}
		want := QuoteSnapshot{Completed: 2, Failed: 1, Attempts: 2, Latency: [4]uint64{2, 2, 2, 2}}
		for range 2 {
			rec := httptest.NewRecorder()
			m.ServeHTTP(rec, httptest.NewRequest("GET", "/metrics", nil))
			var got QuoteSnapshot
			if rec.Code != 200 || rec.Result().Header.Get("Content-Type") != "application/json" || json.Unmarshal(rec.Body.Bytes(), &got) != nil || got != want {
				t.Fatalf("GET /metrics: %d %s", rec.Code, rec.Body.String())
			}
		}
		week6Check(t, &m, want)
	})
}
