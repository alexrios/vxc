package p

import "time"

type Pair[K comparable, V any] struct {
	Key K
	Val V
}

func Sweep[T any](items []T, keep func(T) bool) []T {
	out := make([]T, 0, len(items))
	for _, it := range items {
		switch any(it).(type) {
		case nil:
			continue
		default:
			if keep(it) {
				out = append(out, it)
			}
		}
	}
	return out
}

func Drain(ch chan Pair[string, int], done chan struct{}, d time.Duration) (int, bool) {
	n := 0
	timer := time.NewTimer(d)
	defer timer.Stop()
	for {
		select {
		case p, ok := <-ch:
			if !ok {
				return n, false
			}
			n += p.Val
		case <-done:
			return n, true
		case <-timer.C:
			return n, false
		}
	}
}
