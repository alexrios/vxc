package main

import "context"

var cancel context.CancelFunc

func init() {
	_, cancel = context.WithCancel(context.Background())
}

func setup() {
	defer func() {
		defer cancel()
	}()
}
