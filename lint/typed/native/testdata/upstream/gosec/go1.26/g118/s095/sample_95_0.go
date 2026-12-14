package main

import "context"

var cancel1, cancel2 context.CancelFunc

func init() {
	ctx1, c1 := context.WithCancel(context.Background())
	cancel1 = c1
	_ = ctx1

	ctx2, c2 := context.WithCancel(context.Background()) //@ diag("G118: context cancellation function returned by WithCancel/WithTimeout/WithDeadline is not called")
	cancel2 = c2
	_ = ctx2
}

func shutdown() {
	cancel1()
}

func main() {
	shutdown()
}
