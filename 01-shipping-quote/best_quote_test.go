package main

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

type carrierFunc func(context.Context, string, int) (int, error)

func (f carrierFunc) Quote(ctx context.Context, zone string, grams int) (int, error) {
	return f(ctx, zone, grams)
}

type bestQuoteResult struct {
	price int
	err   error
}

func startBestQuote(ctx context.Context, carriers []Carrier) <-chan bestQuoteResult {
	done := make(chan bestQuoteResult, 1)
	go func() {
		price, err := BestQuote(ctx, carriers, "local", 1200)
		done <- bestQuoteResult{price, err}
	}()
	return done
}

func awaitQuoteTestEvent[T any](t *testing.T, events <-chan T) T {
	t.Helper()
	timer := time.NewTimer(3 * time.Second)
	defer timer.Stop()
	select {
	case event := <-events:
		return event
	case <-timer.C:
		t.Fatal("timed out waiting for test event")
		var zero T
		return zero
	}
}

func TestBestQuoteReturnsMinimum(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	firstTwo := make(chan struct{}, 2)
	cheapStarted := make(chan struct{}, 1)
	releaseCheap := make(chan struct{})
	carriers := []Carrier{
		carrierFunc(func(_ context.Context, zone string, grams int) (int, error) {
			if zone != "local" || grams != 1200 {
				t.Errorf("Quote got (%q, %d), want (local, 1200)", zone, grams)
			}
			firstTwo <- struct{}{}
			return 21_000, nil
		}),
		carrierFunc(func(context.Context, string, int) (int, error) {
			firstTwo <- struct{}{}
			return 0, errors.New("carrier unavailable")
		}),
		carrierFunc(func(ctx context.Context, _ string, _ int) (int, error) {
			cheapStarted <- struct{}{}
			select {
			case <-releaseCheap:
				return 18_000, nil
			case <-ctx.Done():
				return 0, ctx.Err()
			}
		}),
	}
	done := startBestQuote(ctx, carriers)
	awaitQuoteTestEvent(t, firstTwo)
	awaitQuoteTestEvent(t, firstTwo)
	awaitQuoteTestEvent(t, cheapStarted)
	close(releaseCheap)
	got := awaitQuoteTestEvent(t, done)
	if got.price != 18_000 || got.err != nil {
		t.Fatalf("BestQuote = (%d, %v), want (18000, nil)", got.price, got.err)
	}
}

func TestBestQuoteConcurrencyLimit(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var active, peak atomic.Int32
	started := make(chan int32, 4)
	release := make(chan struct{})
	carrier := carrierFunc(func(ctx context.Context, _ string, _ int) (int, error) {
		current := active.Add(1)
		defer active.Add(-1)
		for previous := peak.Load(); current > previous; previous = peak.Load() {
			if peak.CompareAndSwap(previous, current) {
				break
			}
		}
		started <- current
		select {
		case <-release:
			return 18_000, nil
		case <-ctx.Done():
			return 0, ctx.Err()
		}
	})

	done := startBestQuote(ctx, []Carrier{carrier, carrier, carrier, carrier})
	for range 2 {
		awaitQuoteTestEvent(t, started)
	}
	close(release)
	got := awaitQuoteTestEvent(t, done)
	if got.price != 18_000 || got.err != nil || peak.Load() != 2 || len(started) != 2 {
		t.Fatalf("BestQuote = (%d, %v), peak = %d, remaining starts = %d, want (18000, nil), peak = 2, remaining starts = 2", got.price, got.err, peak.Load(), len(started))
	}
}

func TestBestQuoteCancelsActiveCalls(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	started := make(chan struct{}, 3)
	var finished atomic.Int32
	blocking := carrierFunc(func(ctx context.Context, _ string, _ int) (int, error) {
		started <- struct{}{}
		<-ctx.Done()
		finished.Add(1)
		return 0, ctx.Err()
	})
	done := startBestQuote(ctx, []Carrier{blocking, blocking, blocking})
	awaitQuoteTestEvent(t, started)
	awaitQuoteTestEvent(t, started)
	cancel()

	got := awaitQuoteTestEvent(t, done)
	if !errors.Is(got.err, context.Canceled) || finished.Load() != 2 || len(started) != 0 {
		t.Fatalf("error = %v, finished = %d, additional starts = %d, want context.Canceled, 2, 0",
			got.err, finished.Load(), len(started))
	}
}

func TestBestQuoteCancellationTakesPriority(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	started := make(chan struct{}, 1)
	priceReady := make(chan struct{}, 1)
	success := carrierFunc(func(context.Context, string, int) (int, error) {
		priceReady <- struct{}{}
		return 18_000, nil
	})
	blocking := carrierFunc(func(ctx context.Context, _ string, _ int) (int, error) {
		started <- struct{}{}
		<-ctx.Done()
		return 0, ctx.Err()
	})
	done := startBestQuote(ctx, []Carrier{success, blocking})
	awaitQuoteTestEvent(t, priceReady)
	awaitQuoteTestEvent(t, started)
	cancel()

	if got := awaitQuoteTestEvent(t, done); !errors.Is(got.err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", got.err)
	}
}

func TestBestQuoteNoQuotes(t *testing.T) {
	unavailable := carrierFunc(func(context.Context, string, int) (int, error) {
		return 0, errors.New("carrier unavailable")
	})
	for _, tc := range []struct {
		name     string
		carriers []Carrier
	}{
		{"empty", nil},
		{"all failed", []Carrier{unavailable, unavailable}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := awaitQuoteTestEvent(t, startBestQuote(context.Background(), tc.carriers))
			if !errors.Is(got.err, ErrNoQuotes) {
				t.Fatalf("error = %v, want ErrNoQuotes", got.err)
			}
		})
	}
}

func TestBestQuoteAlreadyExpired(t *testing.T) {
	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()

	var calls atomic.Int32
	carrier := carrierFunc(func(context.Context, string, int) (int, error) {
		calls.Add(1)
		return 18_000, nil
	})
	got := awaitQuoteTestEvent(t, startBestQuote(ctx, []Carrier{carrier}))
	if !errors.Is(got.err, context.DeadlineExceeded) || calls.Load() != 0 {
		t.Fatalf("error = %v, calls = %d, want context.DeadlineExceeded and 0 calls", got.err, calls.Load())
	}
}

func TestBestQuoteCancelWithSuccessfulQuotes(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	started := make(chan struct{}, 2)

	carrier := carrierFunc(
		func(ctx context.Context, _ string, _ int) (int, error) {
			started <- struct{}{}
			<-ctx.Done()
			return 18_000, nil
		},
	)

	done := startBestQuote(ctx, []Carrier{carrier, carrier})

	awaitQuoteTestEvent(t, started)
	awaitQuoteTestEvent(t, started)

	cancel()

	got := awaitQuoteTestEvent(t, done)
	if !errors.Is(got.err, context.Canceled) {
		t.Fatalf("got %v, want context.Canceled", got.err)
	}
}
