package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

type week5Event map[string]any

func week5Logs(t *testing.T, b *bytes.Buffer, n int) []week5Event {
	t.Helper()
	var events []week5Event
	dec := json.NewDecoder(bytes.NewReader(b.Bytes()))
	for {
		var event week5Event
		err := dec.Decode(&event)
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("invalid JSON: %v", err)
		}
		events = append(events, event)
	}
	if len(events) != n {
		t.Fatalf("got %d JSON events, want %d", len(events), n)
	}
	return events
}

func week5Check(t *testing.T, got, want week5Event) {
	t.Helper()
	for k, v := range want {
		if got[k] != v {
			t.Errorf("field %s = %v, want %v", k, got[k], v)
		}
	}
}

func TestWeek5HTTP(t *testing.T) {
	for _, tc := range []struct {
		name   string
		codes  []int
		parts  []string
		status int
		level  string
	}{
		{"empty", nil, nil, 200, "INFO"},
		{"implicit", nil, []string{"hello"}, 200, "INFO"},
		{"utf8", nil, []string{"доставка"}, 200, "INFO"},
		{"redirect", []int{302}, nil, 302, "INFO"},
		{"duplicate", []int{400, 500}, []string{"bad", " request"}, 400, "WARN"},
		{"limited", []int{429}, nil, 429, "WARN"},
		{"unavailable", []int{503}, []string{"private-response"}, 503, "ERROR"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var b bytes.Buffer
				logger := slog.New(slog.NewJSONHandler(&b, nil))
				next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					time.Sleep(23 * time.Millisecond)
					data, _ := io.ReadAll(r.Body)
					if string(data) != "private-input" {
						t.Error("request body changed")
					}
					for _, code := range tc.codes {
						w.WriteHeader(code)
					}
					for _, part := range tc.parts {
						_, _ = w.Write([]byte(part))
					}
				})
				req := httptest.NewRequest("POST", "/quote?token=secret123", strings.NewReader("private-input"))
				req.Header.Set("Authorization", "Bearer private-token")
				req.Header.Set("Cookie", "session=abcdef")
				req.Header.Set("X-Request-ID", "req-123")
				rec := httptest.NewRecorder()
				RequestIDMiddleware(LoggingMiddleware(logger, next)).ServeHTTP(rec, req)
				body := strings.Join(tc.parts, "")
				if rec.Code != tc.status || rec.Body.String() != body {
					t.Errorf("unexpected response %d %q", rec.Code, rec.Body.String())
				}
				e := week5Logs(t, &b, 1)[0]
				week5Check(t, e, week5Event{"msg": "http_request_completed", "request_id": "req-123", "level": tc.level, "method": "POST", "path": "/quote", "status": float64(tc.status), "duration_ms": 23.0, "bytes_written": float64(len(body))})
				for _, s := range []string{"private-input", "private-response", "secret123", "private-token", "abcdef"} {
					if strings.Contains(b.String(), s) {
						t.Errorf("sensitive value %q in logs", s)
					}
				}
			})
		})
	}
}

type week5ShortWriter struct{ *httptest.ResponseRecorder }

func (w week5ShortWriter) Write(p []byte) (int, error) { return min(2, len(p)), io.ErrShortWrite }

func TestWeek5PartialWrite(t *testing.T) {
	var b bytes.Buffer
	LoggingMiddleware(slog.New(slog.NewJSONHandler(&b, nil)), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n, err := w.Write([]byte("hello"))
		if n != 2 || err != io.ErrShortWrite {
			t.Errorf("Write = %d, %v", n, err)
		}
	})).ServeHTTP(week5ShortWriter{httptest.NewRecorder()}, httptest.NewRequest("GET", "/", nil))
	week5Check(t, week5Logs(t, &b, 1)[0], week5Event{"bytes_written": 2.0, "status": 200.0})
}

func TestWeek5Concurrent(t *testing.T) {
	var b bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&b, nil))
	c := NewLoggingCarrier("fast", carrierFunc(func(ctx context.Context, z string, w int) (int, error) { return w, nil }), logger)
	h := RequestIDMiddleware(LoggingMiddleware(logger, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, err := c.Quote(r.Context(), "local", len(r.URL.Path))
		if err != nil || p != len(r.URL.Path) {
			t.Error("changed result")
		}
	})))
	var wg sync.WaitGroup
	const count = 100
	for i := range count {
		wg.Go(func() {
			id := fmt.Sprintf("req-%d", i)
			req := httptest.NewRequest("GET", "/"+id, nil)
			req.Header.Set("X-Request-ID", id)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Result().Header.Get("X-Request-ID") != id {
				t.Errorf("wrong ID for %s", id)
			}
		})
	}
	wg.Wait()
	seen := map[string]int{}
	for _, e := range week5Logs(t, &b, 2*count) {
		id, _ := e["request_id"].(string)
		msg, _ := e["msg"].(string)
		if msg == "http_request_completed" && e["path"] != "/"+id {
			t.Fatalf("mixed contexts: %v", e)
		}
		seen[id+"/"+msg]++
	}
	for i := range count {
		for _, msg := range []string{"http_request_completed", "carrier_quote_completed"} {
			key := fmt.Sprintf("req-%d/%s", i, msg)
			if seen[key] != 1 {
				t.Fatalf("%s: got %d events, want 1", key, seen[key])
			}
		}
	}
}
