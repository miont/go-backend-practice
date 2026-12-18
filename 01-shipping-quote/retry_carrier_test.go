//go:build week4

package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func week4Config() RetryConfig {
	return RetryConfig{MaxAttempts: 4, InitialDelay: 100 * time.Millisecond, MaxDelay: 300 * time.Millisecond, Timeout: time.Second}
}

func TestRetryCarrierPolicy(t *testing.T) {
	const ms = time.Millisecond
	tmp := ErrTemporary
	last := fmt.Errorf("attempt 4: %w", tmp)
	unknown := errors.New("bad payload")
	for _, tc := range []struct {
		name    string
		replies []error
		starts  []time.Duration
		want    error
	}{
		{"success", []error{nil}, []time.Duration{0}, nil},
		{"recover", []error{tmp, tmp, nil}, []time.Duration{0, 100 * ms, 300 * ms}, nil},
		{"wrapped", []error{fmt.Errorf("upstream: %w", tmp), nil}, []time.Duration{0, 100 * ms}, nil},
		{"permanent", []error{ErrPermanent}, []time.Duration{0}, ErrPermanent},
		{"unknown", []error{unknown}, []time.Duration{0}, unknown},
		{"canceled", []error{context.Canceled}, []time.Duration{0}, context.Canceled},
		{"deadline", []error{context.DeadlineExceeded}, []time.Duration{0}, context.DeadlineExceeded},
		{"stop_after_retry", []error{tmp, ErrPermanent}, []time.Duration{0, 100 * ms}, ErrPermanent},
		{"exhausted", []error{tmp, tmp, tmp, last}, []time.Duration{0, 100 * ms, 300 * ms, 600 * ms}, last},
		{"single_attempt", []error{tmp}, []time.Duration{0}, tmp},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				cfg := week4Config()
				if tc.name == "single_attempt" {
					cfg.MaxAttempts = 1
				}
				start := time.Now()
				var starts []time.Duration
				c := carrierFunc(func(_ context.Context, z string, w int) (int, error) {
					if z != "local" || w != 1200 {
						t.Errorf("arguments = %q, %d", z, w)
					}
					i := len(starts)
					starts = append(starts, time.Since(start))
					if i >= len(tc.replies) {
						return 0, ErrPermanent
					}
					if err := tc.replies[i]; err != nil {
						return 0, err
					}
					return 18000, nil
				})
				p, err := NewRetryCarrier(c, cfg).Quote(context.Background(), "local", 1200)
				wantPrice := 18000
				if tc.want != nil {
					wantPrice = 0
				}
				if p != wantPrice || !errors.Is(err, tc.want) {
					t.Errorf("got (%d,%v), want (%d,%v)", p, err, wantPrice, tc.want)
				}
				if !slices.Equal(starts, tc.starts) {
					t.Errorf("starts = %v, want %v", starts, tc.starts)
				}
				if got, want := time.Since(start), tc.starts[len(tc.starts)-1]; got != want {
					t.Errorf("elapsed = %s, want %s", got, want)
				}
			})
		})
	}
}

func TestRetryCarrierContext(t *testing.T) {
	const ms = time.Millisecond
	for _, tc := range []struct {
		name    string
		calls   int
		elapsed time.Duration
		want    error
	}{
		{"already_canceled", 0, 0, context.Canceled},
		{"cancel_wait", 1, 50 * ms, context.Canceled},
		{"parent_deadline", 2, 150 * ms, context.DeadlineExceeded},
		{"total_timeout", 2, 250 * ms, context.DeadlineExceeded},
		{"active_call", 2, 250 * ms, context.DeadlineExceeded},
		{"cancel_on_success", 1, 0, context.Canceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				cfg := week4Config()
				cfg.Timeout = 250 * ms
				start := time.Now()
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				switch tc.name {
				case "already_canceled":
					cancel()
				case "cancel_wait":
					time.AfterFunc(50*ms, cancel)
				case "parent_deadline":
					parent, stop := context.WithTimeout(ctx, 150*ms)
					defer stop()
					ctx = parent
				}
				calls := 0
				c := carrierFunc(func(inner context.Context, _ string, _ int) (int, error) {
					calls++
					if tc.name == "cancel_on_success" {
						cancel()
						return 18000, nil
					}
					if tc.name == "active_call" {
						if calls == 1 {
							time.Sleep(80 * ms)
							return 0, ErrTemporary
						}
						select {
						case <-inner.Done():
							return 0, inner.Err()
						case <-time.After(time.Second):
							return 0, ErrPermanent
						}
					}
					return 0, ErrTemporary
				})
				p, err := NewRetryCarrier(c, cfg).Quote(ctx, "local", 1200)
				if p != 0 || !errors.Is(err, tc.want) || calls != tc.calls || time.Since(start) != tc.elapsed {
					t.Errorf("got (%d,%v), %d calls in %s; want (0,%v), %d calls in %s", p, err, calls, time.Since(start), tc.want, tc.calls, tc.elapsed)
				}
			})
		})
	}
}

func TestRetryCarrierJitterBounds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cfg := week4Config()
		cfg.Jitter = true
		cfg.MaxAttempts = 5
		limits := []time.Duration{0, 100 * time.Millisecond, 200 * time.Millisecond, 300 * time.Millisecond, 300 * time.Millisecond}
		for range 16 {
			prev := time.Now()
			calls := 0
			c := carrierFunc(func(context.Context, string, int) (int, error) {
				d := time.Since(prev)
				if calls >= len(limits) || d < 0 || d > limits[calls] {
					t.Errorf("unexpected delay %v before attempt %d", d, calls+1)
					return 0, ErrPermanent
				}
				calls++
				prev = time.Now()
				return 0, ErrTemporary
			})
			_, err := NewRetryCarrier(c, cfg).Quote(context.Background(), "local", 1200)
			if calls != 5 || !errors.Is(err, ErrTemporary) {
				t.Fatalf("calls=%d, err=%v", calls, err)
			}
		}
	})
}

func TestRetryCarrierConcurrent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var calls atomic.Int32
		c := carrierFunc(func(context.Context, string, int) (int, error) { calls.Add(1); return 0, ErrTemporary })
		rc := NewRetryCarrier(c, week4Config())
		const n = 8
		done := make(chan error, n)
		for range n {
			go func() { _, err := rc.Quote(context.Background(), "local", 1200); done <- err }()
		}
		for range n {
			if err := <-done; !errors.Is(err, ErrTemporary) {
				t.Errorf("err = %v", err)
			}
		}
		if calls.Load() != 4*n {
			t.Errorf("calls=%d, want %d", calls.Load(), 4*n)
		}
	})
}

func TestRetryCarrierBestQuote(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		flaky := carrierFunc(func(context.Context, string, int) (int, error) {
			calls++
			if calls == 1 {
				return 0, ErrTemporary
			}
			return 18000, nil
		})
		stable := carrierFunc(func(context.Context, string, int) (int, error) { return 23000, nil })
		p, err := BestQuote(context.Background(), []Carrier{NewRetryCarrier(flaky, week4Config()), stable}, "local", 1200)
		if p != 18000 || err != nil || calls != 2 {
			t.Fatalf("price=%d, err=%v, attempts=%d", p, err, calls)
		}
	})
}
