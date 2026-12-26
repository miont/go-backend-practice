package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestWeek5Carrier(t *testing.T) {
	for _, tc := range []struct {
		result, level string
		err           error
	}{
		{"success", "INFO", nil},
		{"temporary_error", "WARN", ErrTemporary},
		{"permanent_error", "ERROR", ErrPermanent},
		{"timeout", "WARN", context.DeadlineExceeded},
		{"canceled", "INFO", context.Canceled},
		{"unknown_error", "ERROR", errors.New("upstream")},
	} {
		t.Run(tc.result, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var b bytes.Buffer
				logger := slog.New(slog.NewJSONHandler(&b, nil))
				var original error
				if tc.err != nil {
					original = fmt.Errorf("private-diagnostic: %w", tc.err)
				}
				calls := 0
				c := NewLoggingCarrier("cdek", carrierFunc(func(ctx context.Context, z string, w int) (int, error) {
					calls++
					if z != "local" || w != 1200 || RequestIDFromContext(ctx) != "order-7" {
						t.Error("wrong arguments or context")
					}
					time.Sleep(42 * time.Millisecond)
					return 18000, original
				}), logger)
				req := httptest.NewRequest("GET", "/", nil)
				req.Header.Set("X-Request-ID", "order-7")
				RequestIDMiddleware(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
					price, err := c.Quote(r.Context(), "local", 1200)
					if price != 18000 || err != original {
						t.Errorf("changed result (%d,%v)", price, err)
					}
				})).ServeHTTP(httptest.NewRecorder(), req)
				if calls != 1 {
					t.Errorf("carrier calls = %d", calls)
				}
				e := week5Logs(t, &b, 1)[0]
				week5Check(t, e, week5Event{"request_id": "order-7", "carrier": "cdek", "msg": "carrier_quote_completed", "level": tc.level, "result": tc.result, "duration_ms": 42.0})
				p, present := e["price_kopecks"]
				if original == nil && p != 18000.0 || original != nil && present {
					t.Errorf("unexpected price field: %v", e)
				}
				if strings.Contains(b.String(), "private-diagnostic") {
					t.Error("leaked original error")
				}
			})
		})
	}
}

func TestWeek5Retry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var b bytes.Buffer
		logger := slog.New(slog.NewJSONHandler(&b, nil))
		calls := 0
		base := carrierFunc(func(context.Context, string, int) (int, error) {
			calls++
			if calls < 3 {
				return 0, ErrTemporary
			}
			return 18000, nil
		})
		c := NewRetryCarrier(NewLoggingCarrier("cdek", base, logger), RetryConfig{
			MaxAttempts: 3, InitialDelay: 100 * time.Millisecond, MaxDelay: 300 * time.Millisecond, Timeout: time.Second,
		})
		h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, err := BestQuote(r.Context(), []Carrier{c}, "local", 1200)
			if err != nil || p != 18000 {
				t.Errorf("BestQuote = %d, %v", p, err)
			}
			w.WriteHeader(200)
		})
		req := httptest.NewRequest("POST", "/quote", nil)
		req.Header.Set("X-Request-ID", "retry-1")
		RequestIDMiddleware(LoggingMiddleware(logger, h)).ServeHTTP(httptest.NewRecorder(), req)
		events := week5Logs(t, &b, 4)
		for i, result := range []string{"temporary_error", "temporary_error", "success"} {
			level := "WARN"
			if i == 2 {
				level = "INFO"
			}
			week5Check(t, events[i], week5Event{"msg": "carrier_quote_completed", "request_id": "retry-1", "result": result, "level": level, "duration_ms": 0.0})
		}
		week5Check(t, events[3], week5Event{"msg": "http_request_completed", "request_id": "retry-1", "status": 200.0, "duration_ms": 300.0, "level": "INFO"})
	})
}
