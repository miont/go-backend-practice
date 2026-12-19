package main

import (
	"context"
	"errors"
	"math"
	"math/rand"
	"time"
)

var (
	ErrTemporary = errors.New("temporary carrier error")
	ErrPermanent = errors.New("permanent carrier error")
)

type RetryConfig struct {
	MaxAttempts  int // Включая первый вызов.
	InitialDelay time.Duration
	MaxDelay     time.Duration
	Timeout      time.Duration // Общий бюджет на вызовы и паузы.
	Jitter       bool
}

type RetryCarrier struct {
	carrier Carrier
	config  RetryConfig
}

func NewRetryCarrier(carrier Carrier, config RetryConfig) *RetryCarrier {
	return &RetryCarrier{carrier: carrier, config: config}
}

func (rc *RetryCarrier) Quote(ctx context.Context, zone string, weightGrams int) (int, error) {
	// TODO: реализуйте правила из docs/04-retry-carrier.md.

	// Add timeout
	ctx, cancel := context.WithTimeout(ctx, rc.config.Timeout)
	defer cancel()

	var lastCarrierError error

	for attempt := range rc.config.MaxAttempts {
		// Check if timeout or cancel
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}

		// Send request to carrier
		price, err := rc.carrier.Quote(ctx, zone, weightGrams)
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}

		if err == nil { // If succesfuly responded
			return price, nil
		}

		lastCarrierError = err

		// If temporary error - wait and retry
		if errors.Is(err, ErrTemporary) {
			// Calc delay and wait if not last attempt
			delay := calcDelay(attempt, rc.config)
			timer := time.NewTimer(delay)
			select {
			case <-timer.C:
			case <-ctx.Done():
				return 0, ctx.Err()
			}
		} else { // ErrPermanent, cancelation, timeout
			return 0, err
		}
	}

	return 0, lastCarrierError
}

func calcDelay(attempt int, cfg RetryConfig) time.Duration {
	if attempt >= cfg.MaxAttempts-1 {
		return 0
	}

	delay := cfg.InitialDelay * time.Duration(math.Pow(2, float64(attempt)))

	if cfg.Jitter {
		delay = time.Duration(float64(delay) * rand.Float64())
	}

	return min(delay, cfg.MaxDelay)
}
