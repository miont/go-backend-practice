package main

import (
	"context"
	"errors"
	"sync"
)

type Carrier interface {
	Quote(ctx context.Context, zone string, weightGrams int) (priceKopecks int, err error)
}

var ErrNoQuotes = errors.New("no carrier quotes")

type BestQuoteResult struct {
	minPrice  int
	hasResult bool
}

func BestQuote(ctx context.Context, carriers []Carrier, zone string, weightGrams int) (int, error) {
	// TODO: Implement the contract in 02-best-quote.md.

	// Create channels
	tasksChan := make(chan Carrier)
	pricesChan := make(chan int)
	aggDone := make(chan struct{})

	// Start goroutines
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			worker(ctx, tasksChan, pricesChan, zone, weightGrams)
		}()
		// TODO use wg.Go
	}

	var result BestQuoteResult
	go func() {
		defer close(aggDone)
		result = aggregator(ctx, pricesChan)
	}()

	// Send carries to task channel
	for _, carrier := range carriers {
		if ctx.Err() != nil {
			break
		}
		tasksChan <- carrier
	}
	close(tasksChan)

	// Wait workers to finish
	wg.Wait()
	close(pricesChan)

	// Wait aggregator to finish
	<-aggDone

	// Return result
	if ctx.Err() != nil {
		return 0, ctx.Err()
	}
	if result.hasResult {
		return result.minPrice, nil
	} else {
		return 0, ErrNoQuotes
	}
}

func worker(ctx context.Context, tasksChan <-chan Carrier, pricesChan chan<- int, zone string, weightGrams int) {
	for carrier := range tasksChan {
		if ctx.Err() != nil {
			break
		}
		price, err := carrier.Quote(ctx, zone, weightGrams)
		if err == nil {
			pricesChan <- price
		}
	}
}

func aggregator(ctx context.Context, pricesChan <-chan int) BestQuoteResult {
	result := BestQuoteResult{}

	for price := range pricesChan {
		if ctx.Err() != nil {
			break
		}
		if result.hasResult {
			result.minPrice = min(result.minPrice, price)
		} else {
			result.minPrice = price
			result.hasResult = true
		}
	}

	return result
}
