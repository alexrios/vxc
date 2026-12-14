package gocache

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash"
	"io"
	"os"
	"path/filepath"
	"strconv"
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
	now   func() time.Time
	mu    sync.Mutex
	m     map[string]fileEntry
	dirty bool
	seen  map[string]struct{}
}

func newFileHasher(now func() time.Time) *fileHasher {
	return &fileHasher{m: map[string]fileEntry{}, seen: map[string]struct{}{}, now: now}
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
	f.seen[path] = struct{}{}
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
		f.dirty = true
		f.mu.Unlock()
	}
	return out, nil
}

func (f *fileHasher) load(path string) error {
	fh, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	defer fh.Close()
	sc := bufio.NewScanner(fh)
	sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
	f.mu.Lock()
	defer f.mu.Unlock()
	for sc.Scan() {
		parts := strings.SplitN(sc.Text(), " ", 4)
		if len(parts) != 4 {
			continue
		}
		mt, err1 := strconv.ParseInt(parts[0], 10, 64)
		sz, err2 := strconv.ParseInt(parts[1], 10, 64)
		var h [hashSize]byte
		_, err3 := hex.Decode(h[:], []byte(parts[2]))
		if err1 != nil || err2 != nil || err3 != nil {
			continue
		}
		f.m[parts[3]] = fileEntry{fileKey{sz, mt}, h}
	}
	return sc.Err()
}

func (f *fileHasher) save(path string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.dirty && len(f.seen) == len(f.m) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o777); err != nil {
		return err
	}
	tmp, err := createTemp(filepath.Dir(path))
	if err != nil {
		return err
	}
	w := bufio.NewWriterSize(tmp, 256<<10)
	for p, e := range f.m {
		if _, ok := f.seen[p]; !ok || strings.ContainsRune(p, '\n') {
			continue
		}
		fmt.Fprintf(w, "%d %d %x %s\n", e.key.mtime, e.key.size, e.hash, p)
	}
	err = w.Flush()
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	f.dirty = false
	return nil
}
