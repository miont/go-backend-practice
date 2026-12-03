package main

import (
	"context"
	"errors"
)

type Carrier interface {
	Quote(ctx context.Context, zone string, weightGrams int) (priceKopecks int, err error)
}

var ErrNoQuotes = errors.New("no carrier quotes")

func BestQuote(ctx context.Context, carriers []Carrier, zone string, weightGrams int) (int, error) {
	// TODO: Implement the contract in 02-best-quote.md.
	return 0, errors.New("BestQuote is not implemented")
}
