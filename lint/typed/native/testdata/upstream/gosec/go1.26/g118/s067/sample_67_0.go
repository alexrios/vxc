package main

import "context"

func usesBackground() {
	ctx := context.Background()
	_ = ctx
}

func launchWorker(ctx context.Context) {
	go usesBackground() //@ diag("G118: Goroutine uses context.Background/TODO while request-scoped context is available")
}
