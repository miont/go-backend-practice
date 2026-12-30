package main

import (
	"log/slog"
	"net/http"
	"time"
)

func LoggingMiddleware(logger *slog.Logger, next http.Handler) http.Handler {
	return loggingMiddlewareHandler{logger: logger, next: next}
}

type loggingMiddlewareHandler struct {
	logger *slog.Logger
	next   http.Handler
}

type wrappedResponseWriter struct {
	http.ResponseWriter
	status       int
	bytesWritten int
}

func wrapResponseWriter(w http.ResponseWriter) *wrappedResponseWriter {
	return &wrappedResponseWriter{ResponseWriter: w}
}

func (w *wrappedResponseWriter) Write(data []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	n, err := w.ResponseWriter.Write(data)
	w.bytesWritten += n
	return n, err
}

func (w *wrappedResponseWriter) WriteHeader(statusCode int) {
	if w.status != 0 {
		return
	}
	w.status = statusCode
	w.ResponseWriter.WriteHeader(statusCode)
}

func (m loggingMiddlewareHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {

	wrw := wrapResponseWriter(w)

	start := time.Now()
	m.next.ServeHTTP(wrw, r)
	elapsed := time.Since(start)

	ctx := r.Context()
	requestId := RequestIDFromContext(ctx)

	status := wrw.status
	if wrw.bytesWritten == 0 && status == 0 {
		status = http.StatusOK
	}

	level := slog.LevelInfo
	if status >= 500 {
		level = slog.LevelError
	} else if status >= 400 {
		level = slog.LevelWarn
	}

	durationMS := elapsed.Milliseconds()

	m.logger.Log(
		ctx, level, "http_request_completed",
		"request_id", requestId,
		"method", r.Method,
		"path", r.URL.Path,
		"status", status,
		"duration_ms", durationMS,
		"bytes_written", wrw.bytesWritten,
	)
}
