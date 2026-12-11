//go:build week3

package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func assertRateLimitError(t *testing.T, rec *httptest.ResponseRecorder, status int, errorCode string) {
	t.Helper()
	res := rec.Result()
	defer res.Body.Close()
	if res.StatusCode != status {
		t.Fatalf("status = %d, want %d, body = %s", res.StatusCode, status, rec.Body)
	}
	if got := res.Header.Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", got)
	}
	var body errorResponse
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Error != errorCode {
		t.Errorf("error = %q, want %q", body.Error, errorCode)
	}
}

func middlewareRequest(handler http.Handler, clientID string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/v1/shipping/quote",
		strings.NewReader(`{"zone":"local","weight_grams":1200}`))
	req.Header.Set("Content-Type", "application/json")
	if clientID != "" {
		req.Header.Set("X-Client-ID", clientID)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestRateLimitMiddleware(t *testing.T) {
	// A very low positive rate prevents refill during the test.
	limiter := NewRateLimiter(1e-9, 5)
	calls := 0
	handler := RateLimitMiddleware(limiter, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusOK)
	}))

	assertRateLimitError(t, middlewareRequest(handler, ""), http.StatusBadRequest, "missing_client_id")
	assertRateLimitError(t, middlewareRequest(handler, "   "), http.StatusBadRequest, "missing_client_id")
	if calls != 0 {
		t.Fatalf("missing client ID reached handler %d times", calls)
	}

	for range 5 {
		rec := middlewareRequest(handler, "a")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
	}
	assertRateLimitError(t, middlewareRequest(handler, "a"), http.StatusTooManyRequests, "rate_limit_exceeded")
	if rec := middlewareRequest(handler, "b"); rec.Code != http.StatusOK {
		t.Fatalf("client b status = %d, want 200", rec.Code)
	}
	if calls != 6 {
		t.Fatalf("handler calls = %d, want 6", calls)
	}
}

func TestRateLimitMiddlewareShippingQuote(t *testing.T) {
	handler := RateLimitMiddleware(NewRateLimiter(1e-9, 1), routes())
	rec := middlewareRequest(handler, "shipping-client")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var quote quoteResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &quote); err != nil {
		t.Fatal(err)
	}
	if quote.PriceKopecks != 21_000 {
		t.Fatalf("price = %d, want 21000", quote.PriceKopecks)
	}
	assertRateLimitError(t, middlewareRequest(handler, "shipping-client"), http.StatusTooManyRequests, "rate_limit_exceeded")
}
