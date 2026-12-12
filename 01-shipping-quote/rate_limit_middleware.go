package main

import (
	"net/http"
	"strings"
	"time"
)

func RateLimitMiddleware(limiter *RateLimiter, next http.Handler) http.Handler {
	// TODO: Validate X-Client-ID, call Allow, and handle denied requests.
	return RateLimitMiddlewareHandler{limiter: limiter, next: next}
}

type RateLimitMiddlewareHandler struct {
	limiter *RateLimiter
	next    http.Handler
}

func (m RateLimitMiddlewareHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Validate X-Client-ID header
	clientID := strings.TrimSpace(r.Header.Get("X-Client-ID"))
	if clientID == "" {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "missing_client_id"})
		return
	}

	// call Allow
	if m.limiter.Allow(clientID, time.Now()) {
		m.next.ServeHTTP(w, r)
	} else {
		// Handle denied request
		writeJSON(w, http.StatusTooManyRequests, errorResponse{Error: "rate_limit_exceeded"})
		return
	}
}
