package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"regexp"
)

func RequestIDMiddleware(next http.Handler) http.Handler {
	// Проверить или сгенерировать ID, записать его в ответ и контекст.
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Read X-Request-ID header and validate
		requestID := r.Header.Get(requestIDHeader)

		// Generate request ID if missing or incorrect
		if !isValidRequestID(requestID) {
			requestID = generateRequestID()
		}

		// Add request ID to context for next handler and write to response headers
		ctx := context.WithValue(
			r.Context(),
			requestIDKey{},
			requestID,
		)

		w.Header().Set(requestIDHeader, requestID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func RequestIDFromContext(ctx context.Context) string {
	// Вернуть ID, если он задан.
	if val, ok := ctx.Value(requestIDKey{}).(string); ok {
		return val
	}
	return ""
}

const requestIDHeader = "X-Request-ID"

type requestIDKey struct{}

var requestIDPattern = regexp.MustCompile(
	`^[a-zA-Z0-9_-]{1,64}$`,
)

func isValidRequestID(id string) bool {
	return requestIDPattern.MatchString(id)
}

func generateRequestID() string {
	var b [16]byte
	rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
