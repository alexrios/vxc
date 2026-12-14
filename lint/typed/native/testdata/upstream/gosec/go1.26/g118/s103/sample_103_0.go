package main

import "context"

func arrayStore(ctx context.Context) [1]context.CancelFunc {
	var arr [1]context.CancelFunc
	_, cancel := context.WithCancel(ctx)
	arr[0] = cancel
	return arr
}
