package main

import (
	"sync"
	"time"
)

type ClientState struct {
	tokens      float64
	lastUpdated time.Time
	mu          sync.Mutex
}

type RateLimiter struct {
	rate         float64
	capacity     int
	clientStates map[string]*ClientState
	mu           sync.Mutex
}

// NewRateLimiter accepts a positive refill rate and capacity.
func NewRateLimiter(rate float64, capacity int) *RateLimiter {
	return &RateLimiter{
		rate:         rate,
		capacity:     capacity,
		clientStates: make(map[string]*ClientState)}
}

func (rl *RateLimiter) Allow(clientID string, now time.Time) bool {
	// Get client state
	rl.mu.Lock()
	clientState, exists := rl.clientStates[clientID]
	if !exists {
		clientState = &ClientState{tokens: float64(rl.capacity), lastUpdated: now}
		rl.clientStates[clientID] = clientState
	}
	rl.mu.Unlock()

	// Lock client mutex
	clientState.mu.Lock()
	defer clientState.mu.Unlock()

	// Refill tokens
	if now.After(clientState.lastUpdated) {
		clientState.tokens = min(
			clientState.tokens+now.Sub(clientState.lastUpdated).Seconds()*rl.rate,
			float64(rl.capacity))
		clientState.lastUpdated = now
	}

	// Check if there is one whole token
	if clientState.tokens < 1 {
		return false
	}

	clientState.tokens--
	return true
}
