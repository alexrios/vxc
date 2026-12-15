// Package cache holds vxc's on-disk caches: a content-addressed Store for typed packages and Files, the per-file results
// of the syntax tier with a stat index; values are written once under the hash of their inputs and never change.
package cache

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Key names one entry: the SHA-256 of every input that produced the value.
type Key [sha256.Size]byte

// String returns the key in hexadecimal.
func (k Key) String() string { return hex.EncodeToString(k[:]) }

// Store holds immutable entries by key; implementations must be safe for concurrent use and must not retain v after Put returns.
type Store interface {
	Get(k Key) ([]byte, bool, error)
	Put(k Key, v []byte) error
}

// Dir is a Store in a directory: one file per entry under a two-letter fan-out folder, written by rename so a reader
// never sees a partial entry.
type Dir string

// Get returns the entry under k, or false when there is none.
func (d Dir) Get(k Key) ([]byte, bool, error) {
	b, err := os.ReadFile(d.path(k))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	return b, err == nil, err
}

// Put writes v under k; a concurrent Put of the same key is harmless because both write the same bytes.
func (d Dir) Put(k Key, v []byte) error { return writeFile(d.path(k), v) }

// Usage returns the number of entries in d and their bytes; a missing directory is empty.
func (d Dir) Usage() (Usage, error) {
	return usage(string(d), func(p string) (bool, bool) { return !strings.HasPrefix(filepath.Base(p), ".tmp-"), false })
}

// Path returns the file that holds the entry under k, whether or not it exists.
func (d Dir) Path(k Key) string { return d.path(k) }

func (d Dir) path(k Key) string {
	h := k.String()
	return filepath.Join(string(d), h[:2], h)
}

// Memory is a Store in a map, for tests and for a process that keeps its entries resident.
type Memory struct {
	mu sync.Mutex
	m  map[Key][]byte
}

// NewMemory returns an empty in-memory store.
func NewMemory() *Memory { return &Memory{m: map[Key][]byte{}} }

// Get returns the entry under k, or false when there is none.
func (s *Memory) Get(k Key) ([]byte, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.m[k]
	return v, ok, nil
}

// Put stores a copy of v under k.
func (s *Memory) Put(k Key, v []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.m[k] = bytes.Clone(v)
	return nil
}

// Len returns the number of entries.
func (s *Memory) Len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.m)
}

// Layered is a Store that reads Fast first and Slow on a miss, copying what Slow had into Fast, and writes both: a
// resident process keeps its entries in memory and still leaves them on disk for the next process.
type Layered struct {
	Fast, Slow Store
}

// Get returns the entry under k from Fast, or from Slow.
func (l Layered) Get(k Key) ([]byte, bool, error) {
	if v, ok, err := l.Fast.Get(k); ok && err == nil {
		return v, true, nil
	}
	v, ok, err := l.Slow.Get(k)
	if ok && err == nil {
		_ = l.Fast.Put(k, v)
	}
	return v, ok, err
}

// Put writes v under k to Slow, then to Fast.
func (l Layered) Put(k Key, v []byte) error {
	err := l.Slow.Put(k, v)
	if ferr := l.Fast.Put(k, v); err == nil {
		err = ferr
	}
	return err
}
