package main

import "context"

var cancel context.CancelFunc

func init() {
	ctx, c := context.WithCancel(context.Background()) //@ diag("G118: context cancellation function returned by WithCancel/WithTimeout/WithDeadline is not called")
	cancel = c
	_ = ctx
}

func main() {
	// Never calls cancel()
	select {}
}
