package main

import "context"

func cleanups(ctx context.Context) []func() {
	var fns []func()
	_, cancel := context.WithCancel(ctx)
	fns = append(fns, cancel)
	return fns
}
