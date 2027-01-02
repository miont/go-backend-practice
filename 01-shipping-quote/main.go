package main

import (
	"log"
	"log/slog"
	"net/http"
	"os"
	"time"
)

func routes() http.Handler {
	metrics := QuoteMetrics{}

	mux := http.NewServeMux()
	mux.HandleFunc("/v1/shipping/quote", quoteHandler)
	mux.Handle("/metrics", &metrics)
	return mux
}

func main() {
	logger := slog.New(
		slog.NewJSONHandler(os.Stdout, nil),
	)

	var handler http.Handler = routes()

	handler = RateLimitMiddleware(
		NewRateLimiter(2, 5),
		handler,
	)

	handler = LoggingMiddleware(logger, handler)
	handler = RequestIDMiddleware(handler)

	server := &http.Server{
		Addr:              "127.0.0.1:8080",
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("listening on http://%s", server.Addr)
	log.Fatal(server.ListenAndServe())
}
