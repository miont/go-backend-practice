package main

import (
	"context"
	"errors"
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
	// Add timeout
	ctx, cancel := context.WithTimeout(ctx, rc.config.Timeout)
	defer cancel()

	baseDelay := rc.config.InitialDelay

	for attempt := 1; ; attempt++ {
		// Check for timeout or cancel
		if err := ctx.Err(); err != nil {
			return 0, err
		}

		// Send request to carrier
		price, err := rc.carrier.Quote(ctx, zone, weightGrams)

		// Check for timeout or cancel
		if ctxErr := ctx.Err(); ctxErr != nil {
			return 0, ctxErr
		}

		// If succesfuly responded then return result
		if err == nil {
			return price, nil
		}

		// If not temporary error or last attempt then return error
		if !errors.Is(err, ErrTemporary) || attempt >= rc.config.MaxAttempts {
			return 0, err
		}

		// Wait in case of temporary error before next attempt
		delay := baseDelay

		if rc.config.Jitter {
			delay = fullJitter(delay, rand.Float64)
		}

		select {
		case <-time.After(delay):
		case <-ctx.Done():
			return 0, ctx.Err()
		}

		baseDelay += min(baseDelay, rc.config.MaxDelay-baseDelay)
	}
}

func fullJitter(
	delay time.Duration,
	random func() float64,
) time.Duration {
	return time.Duration(float64(delay) * random())
}
