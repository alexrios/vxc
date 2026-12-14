package gocache

import (
	"crypto/sha256"
	"fmt"
	"hash"
	"io"
	"os"
	"strings"
	"sync"
	"time"
)

const racyWindow = 2 * time.Second

const hashSize = sha256.Size

type actionHash struct {
	h     hash.Hash
	trace func(string)
}

func newActionHash(goVersion, name string, trace func(string)) *actionHash {
	a := &actionHash{h: sha256.New(), trace: trace}
	a.h.Write([]byte(stripExperiment(goVersion)))
	if trace != nil {
		trace("name " + name)
	}
	return a
}

func (a *actionHash) printf(format string, args ...any) {
	s := fmt.Sprintf(format, args...)
	a.h.Write([]byte(s))
	if a.trace != nil {
		a.trace(s)
	}
}

func (a *actionHash) sum() [hashSize]byte {
	var out [hashSize]byte
	a.h.Sum(out[:0])
	return out
}

func stripExperiment(version string) string {
	if i := strings.Index(version, " X:"); i >= 0 {
		return version[:i]
	}
	if i := strings.Index(version, "-X:"); i >= 0 {
		return version[:i]
	}
	return version
}

const b64 = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"

func hashToString(h [hashSize]byte) string {
	const chunks = 5
	var dst [chunks * 4]byte
	for i := range chunks {
		v := uint32(h[3*i])<<16 | uint32(h[3*i+1])<<8 | uint32(h[3*i+2])
		dst[4*i+0] = b64[(v>>18)&0x3F]
		dst[4*i+1] = b64[(v>>12)&0x3F]
		dst[4*i+2] = b64[(v>>6)&0x3F]
		dst[4*i+3] = b64[v&0x3F]
	}
	return string(dst[:])
}

type fileKey struct {
	size  int64
	mtime int64
}

type fileEntry struct {
	key  fileKey
	hash [hashSize]byte
}

type fileHasher struct {
	now func() time.Time
	mu  sync.Mutex
	m   map[string]fileEntry
}

func newFileHasher(now func() time.Time) *fileHasher {
	return &fileHasher{m: map[string]fileEntry{}, now: now}
}

func (f *fileHasher) sum(path string) ([hashSize]byte, error) {
	st, err := os.Stat(path)
	if err != nil {
		return [hashSize]byte{}, err
	}
	key := fileKey{st.Size(), st.ModTime().UnixNano()}
	racy := f.now().Sub(st.ModTime()) < racyWindow
	f.mu.Lock()
	e, ok := f.m[path]
	f.mu.Unlock()
	if ok && e.key == key && !racy {
		return e.hash, nil
	}
	fh, err := os.Open(path)
	if err != nil {
		return [hashSize]byte{}, err
	}
	defer fh.Close()
	h := sha256.New()
	if _, err := io.Copy(h, fh); err != nil {
		return [hashSize]byte{}, err
	}
	var out [hashSize]byte
	h.Sum(out[:0])
	if !racy {
		f.mu.Lock()
		f.m[path] = fileEntry{key, out}
		f.mu.Unlock()
	}
	return out, nil
}
