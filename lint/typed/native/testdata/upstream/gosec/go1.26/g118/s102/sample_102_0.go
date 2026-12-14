package main

import "context"

func register(ctx context.Context, key string) map[string]context.CancelFunc {
	m := make(map[string]context.CancelFunc)
	_, cancel := context.WithCancel(ctx)
	m[key] = cancel
	return m
}
