package main

import "context"

type Receiver interface {
	Recv() (interface{}, error)
}

func recvLoop(ctx context.Context, r Receiver) {
	for {
		r.Recv() //@ diag("G104: Errors unhandled"), diag("G118: Long-running loop performs calls without a ctx.Done() cancellation guard")
	}
}
