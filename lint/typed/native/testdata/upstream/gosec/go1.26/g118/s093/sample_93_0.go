package main

import "context"

var cancel context.CancelFunc

func init() {
	ctx, c := context.WithCancel(context.Background())
	cancel = c
	_ = ctx
}

func cleanup() {
	defer cancel()
}

func main() {
	defer cleanup()
	select {}
}
