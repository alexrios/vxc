package main

import "context"

func nestedContext(ctx context.Context) {
	ctx1, cancel1 := context.WithCancel(ctx)
	defer cancel1()

	ctx2, _ := context.WithCancel(ctx1) //@ diag("G118: context cancellation function returned by WithCancel/WithTimeout/WithDeadline is not called")
	_ = ctx2
}
