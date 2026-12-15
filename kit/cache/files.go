package cache

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/versatile-sh/vxc/kit/port"
	"github.com/zeebo/xxh3"
)

// Hash is an XXH3 128-bit hash.
type Hash [16]byte

// Sum returns the hash of b.
func Sum(b []byte) Hash { return xxh3.Hash128(b).Bytes() }

// SumOf returns the hash of the parts, each prefixed by its length so no two lists of parts collide by concatenation.
func SumOf(parts ...[]byte) Hash {
	var stack [sumStack]byte
	buf := stack[:0]
	for _, p := range parts {
		buf = appendPart(buf, p)
	}
	return Sum(buf)
}

const sumStack = 256

func appendPart[T string | []byte](buf []byte, p T) []byte {
	return append(binary.AppendUvarint(buf, uint64(len(p))), p...)
}

const (
	version = "v1"
	// DefaultMax is the size above which the store drops its least recently used files.
	DefaultMax = 1 << 30
	trimEvery  = time.Hour
)

var entryMagic = []byte("vxe1")

// Files is a store of per-file results: entries under a two-letter fan-out folder and one index per linted root. Every
// file is written to a temporary name and renamed, so concurrent runs never read a partial file.
type Files struct {
	dir string
	now port.Clock
	// Max bounds the bytes on disk; past it the oldest files are removed down to three quarters of it.
	Max int64
}

// Open returns the store in dir, creating it, or an error when dir cannot be written.
func Open(dir string, now port.Clock) (*Files, error) {
	s := &Files{dir: filepath.Join(dir, version), now: now, Max: DefaultMax}
	for _, d := range []string{s.entries(), s.indexes()} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			return nil, err
		}
	}
	probe, err := os.CreateTemp(s.dir, ".probe-*")
	if err != nil {
		return nil, err
	}
	return s, errors.Join(probe.Close(), os.Remove(probe.Name()))
}

func (s *Files) entries() string { return filepath.Join(s.dir, "entries") }

func (s *Files) indexes() string { return filepath.Join(s.dir, "index") }

func (s *Files) entry(k Hash) string {
	h := hex.EncodeToString(k[:])
	return filepath.Join(s.entries(), h[:2], h[2:])
}

// Get returns the entry under k; a missing, short or corrupt entry is a miss.
func (s *Files) Get(k Hash) ([]byte, bool) {
	p := s.entry(k)
	b, err := os.ReadFile(filepath.Clean(p))
	if err != nil || len(b) < len(entryMagic)+8 || !bytes.Equal(b[:len(entryMagic)], entryMagic) {
		return nil, false
	}
	body := b[len(entryMagic)+8:]
	if binary.LittleEndian.Uint64(b[len(entryMagic):]) != xxh3.Hash(body) {
		return nil, false
	}
	now := s.now()
	_ = os.Chtimes(p, now, now)
	return body, true
}

// Put writes v under k.
func (s *Files) Put(k Hash, v []byte) error {
	b := make([]byte, 0, len(entryMagic)+8+len(v))
	b = append(b, entryMagic...)
	b = binary.LittleEndian.AppendUint64(b, xxh3.Hash(v))
	b = append(b, v...)
	return writeFile(s.entry(k), b)
}

var (
	knownDirs      sync.Map
	tmpSeq         atomic.Uint64
	tmpPrefixGuard sync.Once
	tmpPrefixName  string
)

func tmpPrefix() string {
	tmpPrefixGuard.Do(func() { tmpPrefixName = ".tmp-" + strconv.Itoa(os.Getpid()) + "-" })
	return tmpPrefixName
}

func ensureDir(dir string) error {
	if _, ok := knownDirs.Load(dir); ok {
		return nil
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	knownDirs.Store(dir, struct{}{})
	return nil
}

func createTemp(dir string) (*os.File, error) {
	name := filepath.Join(dir, tmpPrefix()+strconv.FormatUint(tmpSeq.Add(1), 36))
	f, err := os.OpenFile(filepath.Clean(name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return os.CreateTemp(dir, ".tmp-*")
	}
	return f, err
}

func writeFile(p string, b []byte) error {
	dir := filepath.Dir(p)
	if err := ensureDir(dir); err != nil {
		return err
	}
	tmp, err := createTemp(dir)
	if errors.Is(err, fs.ErrNotExist) {
		knownDirs.Delete(dir)
		if err = ensureDir(dir); err != nil {
			return err
		}
		tmp, err = createTemp(dir)
	}
	if err != nil {
		return err
	}
	_, werr := tmp.Write(b)
	if err := errors.Join(werr, tmp.Close()); err != nil {
		return errors.Join(err, os.Remove(tmp.Name()))
	}
	return os.Rename(tmp.Name(), p)
}

func (s *Files) trim() error {
	stamp := filepath.Join(s.dir, "trimmed")
	now := s.now()
	if fi, err := os.Stat(stamp); err == nil && now.Sub(fi.ModTime()) < trimEvery {
		return nil
	}
	if err := os.WriteFile(stamp, nil, 0o600); err != nil {
		return err
	}
	type file struct {
		path string
		size int64
		mod  time.Time
	}
	var files []file
	var total int64
	err := filepath.WalkDir(s.dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && p != stamp {
			if fi, infoErr := d.Info(); infoErr == nil {
				files = append(files, file{p, fi.Size(), fi.ModTime()})
				total += fi.Size()
			}
		}
		return nil
	})
	if total <= s.Max {
		return err
	}
	slices.SortFunc(files, func(a, b file) int { return a.mod.Compare(b.mod) })
	for _, f := range files {
		if total <= s.Max/4*3 {
			break
		}
		if os.Remove(f.path) == nil {
			total -= f.size
		}
	}
	return err
}

// Usage counts the entries, the indexes and the bytes of a cache directory.
type Usage struct {
	Entries int   `json:"entries"`
	Indexes int   `json:"indexes"`
	Bytes   int64 `json:"bytes"`
}

// Stat returns the usage of the Files store in dir; a missing directory is empty.
func Stat(dir string) (Usage, error) {
	return usage(filepath.Join(dir, version), func(p string) (entry, index bool) {
		return filepath.Base(filepath.Dir(filepath.Dir(p))) == "entries", filepath.Base(filepath.Dir(p)) == "index"
	})
}

func usage(dir string, kind func(path string) (entry, index bool)) (Usage, error) {
	var u Usage
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil || d.IsDir() {
			return err
		}
		if fi, infoErr := d.Info(); infoErr == nil {
			u.Bytes += fi.Size()
		}
		switch entry, index := kind(p); {
		case entry:
			u.Entries++
		case index:
			u.Indexes++
		}
		return nil
	})
	return u, err
}

// Clean removes the store in dir.
func Clean(dir string) error {
	clean := filepath.Clean(dir)
	prefix := clean + string(filepath.Separator)
	knownDirs.Range(func(k, _ any) bool {
		if s, ok := k.(string); ok && (s == clean || strings.HasPrefix(s, prefix)) {
			knownDirs.Delete(k)
		}
		return true
	})
	return os.RemoveAll(dir)
}
