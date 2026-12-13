package main

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func expectAllowedCount(t *testing.T, limiter *RateLimiter, client string, now time.Time, requests, want int) {
	t.Helper()
	allowed := 0
	for range requests {
		if limiter.Allow(client, now) {
			allowed++
		}
	}
	if allowed != want {
		t.Fatalf("%s: allowed %d of %d, want %d", client, allowed, requests, want)
	}
}

func TestRateLimiterInitialBurst(t *testing.T) {
	limiter := NewRateLimiter(2, 5)
	now := time.Unix(0, 0)
	expectAllowedCount(t, limiter, "a", now, 5, 5)
	expectAllowedCount(t, limiter, "a", now, 1, 0)
}

func TestRateLimiterRefill(t *testing.T) {
	tests := []struct {
		name  string
		delay time.Duration
		want  int
	}{
		{"quarter second", 250 * time.Millisecond, 0},
		{"half second", 500 * time.Millisecond, 1},
		{"one second", time.Second, 2},
		{"capacity cap", 10 * time.Second, 5},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			limiter := NewRateLimiter(2, 5)
			now := time.Unix(0, 0)
			expectAllowedCount(t, limiter, "a", now, 6, 5)
			expectAllowedCount(t, limiter, "a", now.Add(tc.delay), 6, tc.want)
		})
	}
}

func TestRateLimiterFractionalRefill(t *testing.T) {
	limiter := NewRateLimiter(2, 5)
	now := time.Unix(0, 0)
	expectAllowedCount(t, limiter, "a", now, 5, 5)

	expectAllowedCount(t, limiter, "a", now.Add(250*time.Millisecond), 1, 0)
	// Repeated requests at the same time must not count elapsed time twice.
	expectAllowedCount(t, limiter, "a", now.Add(250*time.Millisecond), 3, 0)
	expectAllowedCount(t, limiter, "a", now.Add(500*time.Millisecond), 2, 1)
	expectAllowedCount(t, limiter, "a", now.Add(750*time.Millisecond), 1, 0)
	expectAllowedCount(t, limiter, "a", now.Add(time.Second), 2, 1)
}

func TestRateLimiterIndependentClients(t *testing.T) {
	limiter := NewRateLimiter(2, 5)
	now := time.Unix(0, 0)
	expectAllowedCount(t, limiter, "a", now, 6, 5)
	expectAllowedCount(t, limiter, "b", now, 6, 5)
	expectAllowedCount(t, limiter, "a", now, 1, 0)
}

func TestRateLimiterCustomParameters(t *testing.T) {
	limiter := NewRateLimiter(4, 2)
	now := time.Unix(0, 0)
	expectAllowedCount(t, limiter, "a", now, 3, 2)
	expectAllowedCount(t, limiter, "a", now.Add(250*time.Millisecond), 2, 1)
}

func TestRateLimiterConcurrentRequests(t *testing.T) {
	limiter := NewRateLimiter(2, 5)
	now := time.Unix(0, 0)
	start := make(chan struct{})

	var wg sync.WaitGroup
	var allowed atomic.Int32
	for range 100 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			if limiter.Allow("a", now) {
				allowed.Add(1)
			}
		}()
	}
	close(start)
	wg.Wait()
	if got := allowed.Load(); got != 5 {
		t.Fatalf("concurrent requests allowed: %d, want 5", got)
	}
}

func TestRateLimiterOutOfOrderTimestamp(t *testing.T) {
	limiter := NewRateLimiter(2, 5)
	now := time.Unix(0, 0)
	expectAllowedCount(t, limiter, "a", now, 5, 5)
	expectAllowedCount(t, limiter, "a", now.Add(500*time.Millisecond), 1, 1)
	// Concurrent callers can obtain timestamps in a different order from locking.
	expectAllowedCount(t, limiter, "a", now.Add(250*time.Millisecond), 1, 0)
	expectAllowedCount(t, limiter, "a", now.Add(750*time.Millisecond), 1, 0)
	expectAllowedCount(t, limiter, "a", now.Add(time.Second), 1, 1)
}

func TestRateLimiterPartialBucket(t *testing.T) {
	limiter := NewRateLimiter(2, 5)
	now := time.Unix(0, 0)

	// В корзине остаётся 4 токена.
	expectAllowedCount(t, limiter, "a", now, 1, 1)

	// После длительной паузы доступно максимум 5.
	expectAllowedCount(
		t, limiter, "a",
		now.Add(10*time.Second),
		10, 5,
	)
}
