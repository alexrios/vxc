package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"
)

var cancel context.CancelFunc

func init() {
	ctx, c := context.WithCancel(context.Background())
	cancel = c
	_ = ctx
}

func handleSignal() {
	cancel()
}

func main() {
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGTERM, syscall.SIGINT)
	go func() {
		<-sigChan
		handleSignal()
	}()
	select {}
}
