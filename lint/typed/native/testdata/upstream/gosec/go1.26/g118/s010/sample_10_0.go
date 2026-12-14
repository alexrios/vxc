package main

import "context"

func work(ctx context.Context) {
	child, _ := context.WithCancel(ctx) //@ diag("G118: context cancellation function returned by WithCancel/WithTimeout/WithDeadline is not called")
	_ = child
}
