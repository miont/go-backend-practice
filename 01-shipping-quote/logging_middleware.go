package main

import (
	"log/slog"
	"net/http"
	"time"
)

func LoggingMiddleware(logger *slog.Logger, next http.Handler) http.Handler {
	return LoggingMiddlewareHandler{logger: logger, next: next}
}

type LoggingMiddlewareHandler struct {
	logger *slog.Logger
	next   http.Handler
}

type WrappedResponseWriter struct {
	responseWriter http.ResponseWriter
	status         int
	bytesWritten   int
}

func wrap(w http.ResponseWriter) *WrappedResponseWriter {
	return &WrappedResponseWriter{responseWriter: w}
}

func (w *WrappedResponseWriter) Header() http.Header {
	return w.responseWriter.Header()
}

func (w *WrappedResponseWriter) Write(data []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	n, err := w.responseWriter.Write(data)
	w.bytesWritten += n
	return n, err
}

func (w *WrappedResponseWriter) WriteHeader(statusCode int) {
	if w.status == 0 {
		w.status = statusCode
	}
	w.responseWriter.WriteHeader(statusCode)
}

func (m LoggingMiddlewareHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {

	wrw := wrap(w)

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

	duration_ms := elapsed.Milliseconds()

	m.logger.Log(
		ctx, level, "http_request_completed",
		"request_id", requestId,
		"method", "POST",
		"path", r.URL.Path,
		"status", status,
		"duration_ms", duration_ms,
		"bytes_written", wrw.bytesWritten,
	)
}
