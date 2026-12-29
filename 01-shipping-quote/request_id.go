package main

import (
	"context"
	"encoding/hex"
	"math/rand"
	"net/http"
	"strings"
)

func RequestIDMiddleware(next http.Handler) http.Handler {
	// Проверить или сгенерировать ID, записать его в ответ и контекст.
	return RequestIDMiddlewareHandler{next: next}
}

type RequestIDMiddlewareHandler struct {
	next http.Handler
}

func RequestIDFromContext(ctx context.Context) string {
	// Вернуть ID, если он задан.
	if val, ok := ctx.Value(contextKey).(string); ok {
		return val
	}
	return ""
}

const requestIdHeader = "X-Request-ID"
const contextKey = "requestID"

func (m RequestIDMiddlewareHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Read X-Request-ID header and validate
	requestId := r.Header.Get(requestIdHeader)

	// Generate request ID if missing or incorrect
	if !isValid(requestId) {
		requestId = generate()
	}

	// Add request ID to context for next handler and write to response headers
	r = r.WithContext(context.WithValue(r.Context(), contextKey, requestId))
	w.Header().Set(requestIdHeader, requestId)
	m.next.ServeHTTP(w, r)
}

func isValid(requestId string) bool {
	length := len([]rune(requestId))
	if length < 1 || length > 64 {
		return false
	}

	return !strings.ContainsFunc(requestId, func(r rune) bool {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			return false
		}
		if r == '_' || r == '-' {
			return false
		}
		return true
	})
}

func generate() string {
	var bytes []byte
	for range 16 {
		bytes = append(bytes, byte(rand.Intn(256)))
	}
	return hex.EncodeToString(bytes)
}
