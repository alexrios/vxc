package main

import "context"

var cancel context.CancelFunc

func init() {
	_, cancel = context.WithCancel(context.Background())
}

func invoke(fn func()) {
	fn()
}

func execute() {
	invoke(cancel)
}
