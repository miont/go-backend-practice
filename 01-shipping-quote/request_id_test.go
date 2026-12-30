package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

func TestWeek5RequestID(t *testing.T) {
	if got := RequestIDFromContext(context.Background()); got != "" {
		t.Errorf("empty context: got %q", got)
	}
	seen := map[string]bool{}
	for _, tc := range []struct {
		name, in string
		keep     bool
	}{
		{"valid", "Order_42-X", true}, {"max", strings.Repeat("a", 64), true}, {"min", "Z", true},
		{"missing", "", false}, {"another", "", false}, {"space", "ab cd", false}, {"unicode", "тест", false}, {"too_long", strings.Repeat("a", 65), false}, {"punctuation", "a.b", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			type marker struct{}
			req := httptest.NewRequestWithContext(context.WithValue(context.Background(), marker{}, 42), "GET", "/", nil)
			if tc.in != "" {
				req.Header.Set("X-Request-ID", tc.in)
			}
			rec := httptest.NewRecorder()
			var id string
			calls := 0
			RequestIDMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				id = RequestIDFromContext(r.Context())
				if r.Context().Value(marker{}) != 42 {
					t.Error("parent context lost")
				}
				w.WriteHeader(204)
			})).ServeHTTP(rec, req)
			if calls != 1 || rec.Code != 204 {
				t.Fatalf("calls=%d, status=%d", calls, rec.Code)
			}
			if h := rec.Result().Header.Get("X-Request-ID"); h != id {
				t.Errorf("response ID %q, context ID %q", h, id)
			}
			if tc.keep {
				if id != tc.in {
					t.Errorf("got %q, want %q", id, tc.in)
				}
			} else {
				if !regexp.MustCompile("^[0-9a-fA-F]{32}$").MatchString(id) || seen[id] {
					t.Errorf("expected a fresh 32-digit hex ID, got %q", id)
				}
				seen[id] = true
			}
		})
	}
}

func TestForeignContextKey(t *testing.T) {
	ctx := context.WithValue(
		context.Background(),
		"requestID",
		"foreign",
	)

	if got := RequestIDFromContext(ctx); got != "" {
		t.Errorf("unexpected ID: %q", got)
	}
}
