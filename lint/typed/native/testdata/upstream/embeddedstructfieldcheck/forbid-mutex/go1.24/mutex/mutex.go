package mutex

import "sync"

type MutextEmbedded struct {
	sync.Mutex //@ diag(re`sync.Mutex should not be embedded`)
}

type MutextNotEmbedded struct {
	mu sync.Mutex
}

type PointerMutextEmbedded struct {
	*sync.Mutex //@ diag(re`sync.Mutex should not be embedded`)
}

type RWMutextEmbedded struct {
	sync.RWMutex //@ diag(re`sync.RWMutex should not be embedded`)
}

type RWMutextNotEmbedded struct {
	mu sync.RWMutex
}

type PointerRWMutextEmbedded struct {
	*sync.RWMutex //@ diag(re`sync.RWMutex should not be embedded`)
}
