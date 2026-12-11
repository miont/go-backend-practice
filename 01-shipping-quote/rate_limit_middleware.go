package main

import "net/http"

func RateLimitMiddleware(limiter *RateLimiter, next http.Handler) http.Handler {
	// TODO: Validate X-Client-ID, call Allow, and handle denied requests.
	return next
}
