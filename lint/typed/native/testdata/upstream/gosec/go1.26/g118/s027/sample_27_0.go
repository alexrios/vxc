package main

import "context"

func storeCancel(ctx context.Context) {
	_, cancel := context.WithCancel(ctx) //@ diag("G118: context cancellation function returned by WithCancel/WithTimeout/WithDeadline is not called")
	_ = cancel
}
