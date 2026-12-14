package main

import "context"

type Runner struct {
	stop context.CancelFunc
}

func launch(ctx context.Context) {
	r := &Runner{}
	_, r.stop = context.WithCancel(ctx)
	defer func() {
		r.stop()
	}()
}
