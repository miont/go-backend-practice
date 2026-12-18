package main

import (
	"context"
	"errors"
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
	return 0, errors.New("RetryCarrier.Quote is not implemented")
}
