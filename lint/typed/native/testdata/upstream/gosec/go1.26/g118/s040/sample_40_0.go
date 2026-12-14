package main

import "context"

func makeInterface(ctx context.Context) {
	_, cancel := context.WithCancel(ctx) //@ diag("G118: context cancellation function returned by WithCancel/WithTimeout/WithDeadline is not called")
	var iface interface{} = cancel
	defer iface.(func())()
}
