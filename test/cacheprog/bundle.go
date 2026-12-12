package cacheprog

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"github.com/versatile-sh/vxc/kit/cache"
	"github.com/versatile-sh/vxc/test/recovery"
)

const (
	maxBodyBytes = 512 << 20
	maxMetaBytes = 1 << 20
	installers   = 8

	maxUnpackBytes = 1 << 30
	maxEntries     = 16384
	maxMetas       = 8192
)

func validName(n string) bool {
	if len(n) != 2+1+2*sha256.Size || n[2] != '/' {
		return false
	}
	for i := 0; i < len(n); i++ {
		if c := n[i]; i != 2 && (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// Bundle counts what Unpack installed: verified bodies, entries that pointed at them, bodies already present, and the
// entries it refused.
type Bundle struct {
	Bodies, Metas, Present, Dropped int
	Bytes                           int64
}

// Pack writes every entry of local to w as a gzip-compressed tar and returns how many it wrote; the entry order is
// fixed, so the same directory packs to the same bytes.
func Pack(local cache.Dir, w io.Writer) (int, error) {
	var names []string
	err := filepath.WalkDir(string(local), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(string(local), p)
		if err == nil && validName(filepath.ToSlash(rel)) {
			names = append(names, filepath.ToSlash(rel))
		}
		return err
	})
	if err != nil {
		return 0, err
	}
	sort.Strings(names)
	gz := gzip.NewWriter(w)
	tw := tar.NewWriter(gz)
	for _, n := range names {
		b, err := os.ReadFile(filepath.Join(string(local), filepath.FromSlash(n)))
		if err != nil {
			return 0, err
		}
		if err := tw.WriteHeader(&tar.Header{Name: n, Mode: 0o600, Size: int64(len(b)), Typeflag: tar.TypeReg}); err != nil {
			return 0, err
		}
		if _, err := tw.Write(b); err != nil {
			return 0, err
		}
	}
	if err := errors.Join(tw.Close(), gz.Close()); err != nil {
		return 0, err
	}
	return len(names), nil
}

// ErrTooLarge reports a bundle that exceeds the unpack, entry or meta limits; nothing of it is installed.
var ErrTooLarge = errors.New("bundle over its size limits")

// Unpack installs a bundle from Pack into local, keeping a body only when its name is its hash and an entry only when its
// body is present at the stated size; it stages everything first, so an error or a bundle over the limits leaves local as it was.
func Unpack(r io.Reader, local cache.Dir) (Bundle, error) {
	if err := os.MkdirAll(string(local), 0o750); err != nil {
		return Bundle{}, err
	}
	stage, err := os.MkdirTemp(string(local), ".unpack-")
	if err != nil {
		return Bundle{}, err
	}
	defer os.RemoveAll(stage)
	st, err := unpackInto(r, local, cache.Dir(stage))
	if err != nil {
		return st, err
	}
	return st, promote(stage, local)
}

func promote(stage string, local cache.Dir) error {
	fan, err := os.ReadDir(stage)
	if err != nil {
		return err
	}
	for _, d := range fan {
		if !d.IsDir() {
			continue
		}
		files, err := os.ReadDir(filepath.Join(stage, d.Name()))
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Join(string(local), d.Name()), 0o750); err != nil {
			return err
		}
		for _, f := range files {
			dst := filepath.Join(string(local), d.Name(), f.Name())
			if _, statErr := os.Stat(dst); statErr == nil {
				continue
			}
			if err := os.Rename(filepath.Join(stage, d.Name(), f.Name()), dst); err != nil {
				return err
			}
		}
	}
	return nil
}

func unpackInto(r io.Reader, local, stage cache.Dir) (Bundle, error) {
	var st Bundle
	gz, err := gzip.NewReader(r)
	if err != nil {
		return st, err
	}
	tr := tar.NewReader(gz)
	metas := map[cache.Key][]byte{}
	var (
		entries               int
		total                 int64
		mu                    sync.Mutex
		writers               sync.WaitGroup
		guard                 recovery.Guard
		failed                error
		bodies, present, size int
	)
	slots := make(chan struct{}, installers)
	install := func(k cache.Key, b []byte) {
		_, statErr := os.Stat(local.Path(k))
		var err error
		if statErr != nil {
			err = stage.Put(k, b)
		}
		mu.Lock()
		defer mu.Unlock()
		switch {
		case err != nil:
			failed = errors.Join(failed, err)
		case statErr == nil:
			present++
		default:
			bodies++
			size += len(b)
		}
	}
	finish := func(err error) (Bundle, error) {
		writers.Wait()
		guard.Rethrow()
		st.Bodies, st.Present, st.Bytes = bodies, present, int64(size)
		return st, errors.Join(err, failed)
	}
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return finish(err)
		}
		entries++
		total += h.Size
		if entries > maxEntries || total > maxUnpackBytes {
			return finish(ErrTooLarge)
		}
		k, ok := entryKey(h)
		if !ok {
			st.Dropped++
			continue
		}
		b, err := io.ReadAll(io.LimitReader(tr, maxBodyBytes+1))
		if err != nil {
			return finish(err)
		}
		switch {
		case len(b) > maxBodyBytes:
			st.Dropped++
		case k == key("body", digest(b)):
			slots <- struct{}{}
			writers.Add(1)
			go func() {
				defer guard.Done(func() { <-slots; writers.Done() })
				install(k, b)
			}()
		case len(b) <= maxMetaBytes:
			if len(metas) >= maxMetas {
				return finish(ErrTooLarge)
			}
			metas[k] = b
		default:
			st.Dropped++
		}
	}
	if _, err := io.Copy(io.Discard, io.LimitReader(gz, 1<<24)); err != nil {
		return finish(err)
	}
	if st, err := finish(nil); err != nil {
		return st, err
	}
	for k, raw := range metas {
		var m meta
		if json.Unmarshal(raw, &m) != nil || len(m.OutputID) != sha256.Size {
			st.Dropped++
			continue
		}
		bk := key("body", m.OutputID)
		info, err := os.Stat(stage.Path(bk))
		if err != nil {
			info, err = os.Stat(local.Path(bk))
		}
		if err != nil || info.Size() != m.Size {
			st.Dropped++
			continue
		}
		if err := stage.Put(k, raw); err != nil {
			return st, err
		}
		st.Metas++
	}
	return st, nil
}

func digest(b []byte) []byte {
	s := sha256.Sum256(b)
	return s[:]
}

func entryKey(h *tar.Header) (cache.Key, bool) {
	var k cache.Key
	if h.Typeflag != tar.TypeReg || !validName(h.Name) {
		return k, false
	}
	raw, err := hex.DecodeString(h.Name[3:])
	if err != nil || len(raw) != len(k) || h.Name[:2] != h.Name[3:5] {
		return k, false
	}
	copy(k[:], raw)
	return k, true
}

// String describes what Unpack installed and dropped.
func (b Bundle) String() string {
	return fmt.Sprintf("%d bodies, %d entries, %d already present, %d dropped", b.Bodies, b.Metas, b.Present, b.Dropped)
}
