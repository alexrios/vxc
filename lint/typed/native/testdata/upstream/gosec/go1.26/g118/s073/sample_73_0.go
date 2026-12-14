package main

import "context"

func spawnWithBg(ctx context.Context) {
	bg := context.Background()
	go func(c context.Context) { //@ diag("G118: Goroutine uses context.Background/TODO while request-scoped context is available")
		_ = c
	}(bg)
}
