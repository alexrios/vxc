package gocache

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

const (
	hexSize   = hashSize * 2
	entrySize = 2 + 1 + hexSize + 1 + hexSize + 1 + 20 + 1 + 20 + 1
)

// Cache is a GOCACHE directory in the format of cmd/go/internal/cache.
type Cache struct {
	Dir string
	Now func() time.Time
}

// Entry is a decoded action entry.
type Entry struct {
	OutputID [hashSize]byte
	Size     int64
}

// ErrMiss wraps every lookup failure; it is only ever a miss, never a wrong object.
var ErrMiss = errors.New("gocache: cache entry not found")

func (c Cache) fileName(id [hashSize]byte, key string) string {
	return filepath.Join(c.Dir, fmt.Sprintf("%02x", id[0]), fmt.Sprintf("%x", id)+"-"+key)
}

// OutputFile returns the path of the output file with the given output ID.
func (c Cache) OutputFile(out [hashSize]byte) string { return c.fileName(out, "d") }

// Get reads the action entry for id.
func (c Cache) Get(id [hashSize]byte) (Entry, error) {
	f, err := os.Open(c.fileName(id, "a"))
	if err != nil {
		return Entry{}, fmt.Errorf("%w: %w", ErrMiss, err)
	}
	defer f.Close()
	entry := make([]byte, entrySize+1)
	n, err := io.ReadFull(f, entry)
	if n != entrySize || !errors.Is(err, io.ErrUnexpectedEOF) {
		return Entry{}, fmt.Errorf("%w: malformed entry", ErrMiss)
	}
	if entry[0] != 'v' || entry[1] != '1' || entry[2] != ' ' || entry[3+hexSize] != ' ' || entry[3+hexSize+1+hexSize] != ' ' || entry[3+hexSize+1+hexSize+1+20] != ' ' || entry[entrySize-1] != '\n' {
		return Entry{}, fmt.Errorf("%w: invalid header", ErrMiss)
	}
	var got, out [hashSize]byte
	if _, err := hex.Decode(got[:], entry[3:3+hexSize]); err != nil || got != id {
		return Entry{}, fmt.Errorf("%w: mismatched id", ErrMiss)
	}
	if _, err := hex.Decode(out[:], entry[4+hexSize:4+2*hexSize]); err != nil {
		return Entry{}, fmt.Errorf("%w: bad output id", ErrMiss)
	}
	sz := entry[5+2*hexSize : 5+2*hexSize+20]
	i := 0
	for i < len(sz) && sz[i] == ' ' {
		i++
	}
	size, err := strconv.ParseInt(string(sz[i:]), 10, 64)
	if err != nil || size < 0 {
		return Entry{}, fmt.Errorf("%w: bad size", ErrMiss)
	}
	return Entry{OutputID: out, Size: size}, nil
}

// Put stores file as the output of id, writing the -d and -a files like the go command.
func (c Cache) Put(id [hashSize]byte, file string) (Entry, error) {
	f, err := os.Open(file)
	if err != nil {
		return Entry{}, err
	}
	defer f.Close()
	h := sha256.New()
	size, err := io.Copy(h, f)
	if err != nil {
		return Entry{}, err
	}
	var out [hashSize]byte
	h.Sum(out[:0])
	if err := c.copyOutput(f, out, size); err != nil {
		return Entry{}, err
	}
	if err := c.putIndexEntry(id, out, size); err != nil {
		return Entry{}, err
	}
	return Entry{OutputID: out, Size: size}, nil
}

func (c Cache) copyOutput(src *os.File, out [hashSize]byte, size int64) error {
	name := c.fileName(out, "d")
	if st, err := os.Stat(name); err == nil && st.Size() == size {
		if got, err := fileSum(name); err == nil && got == out {
			return nil
		}
	}
	if err := os.MkdirAll(filepath.Dir(name), 0o777); err != nil {
		return err
	}
	if _, err := src.Seek(0, io.SeekStart); err != nil {
		return err
	}
	tmp, err := createTemp(filepath.Dir(name))
	if err != nil {
		return err
	}
	_, err = io.Copy(tmp, src)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), name)
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
	}
	return err
}

func (c Cache) putIndexEntry(id, out [hashSize]byte, size int64) error {
	entry := fmt.Sprintf("v1 %x %x %20d %20d\n", id, out, size, c.now().UnixNano())
	name := c.fileName(id, "a")
	if err := os.MkdirAll(filepath.Dir(name), 0o777); err != nil {
		return err
	}
	tmp, err := createTemp(filepath.Dir(name))
	if err != nil {
		return err
	}
	_, err = tmp.WriteString(entry)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), name)
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
	}
	return err
}

func fileSum(path string) ([hashSize]byte, error) {
	var out [hashSize]byte
	f, err := os.Open(path)
	if err != nil {
		return out, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return out, err
	}
	h.Sum(out[:0])
	return out, nil
}

func createTemp(dir string) (*os.File, error) {
	for range 100 {
		name := filepath.Join(dir, fmt.Sprintf(".put-%d-%x", os.Getpid(), randomSuffix()))
		f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
		if !errors.Is(err, os.ErrExist) {
			return f, err
		}
	}
	return nil, errors.New("gocache: no temporary name")
}

func (c Cache) now() time.Time {
	if c.Now == nil {
		return time.Unix(0, 0)
	}
	return c.Now()
}

func randomSuffix() []byte {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return b
}
