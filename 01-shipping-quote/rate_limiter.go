package main

import "time"

type RateLimiter struct {
	// TODO: Add the shared state and synchronization.
}

// NewRateLimiter accepts a positive refill rate and capacity.
func NewRateLimiter(rate float64, capacity int) *RateLimiter {
	// TODO: Initialize the limiter.
	return &RateLimiter{}
}

func (rl *RateLimiter) Allow(clientID string, now time.Time) bool {
	// TODO: Implement Token Bucket for each client.
	return false
}
