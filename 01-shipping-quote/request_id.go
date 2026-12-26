package main

import (
	"context"
	"net/http"
)

func RequestIDMiddleware(next http.Handler) http.Handler {
	// TODO: проверить или сгенерировать ID, записать его в ответ и контекст.
	return next
}

func RequestIDFromContext(ctx context.Context) string {
	// TODO: вернуть ID, если он задан.
	return ""
}
