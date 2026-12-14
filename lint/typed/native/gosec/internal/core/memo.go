package core

import (
	"regexp"
	"sync"
)

const memoCapacity = 1 << 16

// Memo remembers, for one configuration, the results of the costly string checks of the rules across packages.
type Memo struct {
	mu      sync.Mutex
	entries map[any]any
}

func newMemo() *Memo {
	return &Memo{entries: map[any]any{}}
}

// Get returns the result remembered for key.
func (m *Memo) Get(key any) (any, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.entries[key]
	return v, ok
}

// Add remembers the result of key, forgetting every other one when the memo is full.
func (m *Memo) Add(key, value any) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.entries) >= memoCapacity {
		clear(m.entries)
	}
	m.entries[key] = value
}

var compiled sync.Map

// MustCompile returns the compiled pattern, compiling each distinct pattern once per process; it panics as
// regexp.MustCompile does.
func MustCompile(pattern string) *regexp.Regexp {
	if re, ok := compiled.Load(pattern); ok {
		return re.(*regexp.Regexp)
	}
	re, _ := compiled.LoadOrStore(pattern, regexp.MustCompile(pattern))
	return re.(*regexp.Regexp)
}
