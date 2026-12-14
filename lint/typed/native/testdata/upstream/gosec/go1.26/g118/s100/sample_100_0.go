package main

import (
	"context"
	"time"
)

func main() {
	defers := make([]func(), 0, 1)
	defer func() {
		for _, fn := range defers {
			fn()
		}
	}()

	_, cancel := context.WithTimeout(context.Background(), time.Second)
	defers = append(defers, cancel)
}
