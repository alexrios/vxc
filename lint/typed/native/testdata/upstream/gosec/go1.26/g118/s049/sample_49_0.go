package main

import "context"

type Sender interface {
	Send(interface{}) error
}

func sendLoop(ctx context.Context, s Sender) {
	for {
		s.Send("data") //@ diag("G104: Errors unhandled"), diag("G118: Long-running loop performs calls without a ctx.Done() cancellation guard")
	}
}
