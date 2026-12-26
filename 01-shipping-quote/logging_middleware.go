package main

import (
	"log/slog"
	"net/http"
)

func LoggingMiddleware(logger *slog.Logger, next http.Handler) http.Handler {
	// TODO: измерить время, статус и размер ответа, записать итоговое событие.
	return next
}
