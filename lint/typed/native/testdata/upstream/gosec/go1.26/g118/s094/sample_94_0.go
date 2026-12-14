package main

import "context"

var cancel context.CancelFunc

func init() {
	ctx, c := context.WithCancel(context.Background())
	cancel = c
	_ = ctx
}

func background() {
	go func() {
		cancel()
	}()
}

func main() {
	background()
}
