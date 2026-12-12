package build

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
)

const sumBuffer = 64 << 10

var (
	sumBuffers = sync.Pool{New: func() any { b := make([]byte, sumBuffer); return &b }}
	exportSums sync.Map
)

type exportSum struct {
	once sync.Once
	sum  string
	err  error
}

type readerOnly struct{ io.Reader }

func hashFile(h hash.Hash, f *os.File) error {
	buf := sumBuffers.Get().(*[]byte)
	defer sumBuffers.Put(buf)
	_, err := io.CopyBuffer(h, readerOnly{f}, *buf)
	return err
}

func fileSum(path string) (string, error) {
	f, err := openFile(path, os.O_RDONLY)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if err := hashFile(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

var errNoExport = errors.New("no export data")

func exportData(archive string) (string, error) {
	f, err := openFile(archive, os.O_RDONLY)
	if err != nil {
		return "", err
	}
	defer f.Close()
	buf := sumBuffers.Get().(*[]byte)
	defer sumBuffers.Put(buf)
	b := *buf
	n, err := io.ReadFull(f, b)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		return "", err
	}
	b = b[:n]
	if len(b) < 8+60 || string(b[:8]) != "!<arch>\n" || strings.TrimRight(string(b[8:24]), " /") != "__.PKGDEF" {
		return "", fmt.Errorf("%s: %w", archive, errNoExport)
	}
	size, err := strconv.ParseInt(strings.TrimSpace(string(b[8+48:8+58])), 10, 64)
	if err != nil {
		return "", err
	}
	member := b[8+60:]
	if int64(len(member)) > size {
		member = member[:size]
	}
	i := bytes.Index(member, []byte("\n$$B\n"))
	if i < 0 {
		return "", fmt.Errorf("%s: %w", archive, errNoExport)
	}
	h := sha256.New()
	h.Write(member[i:])
	if rest := size - int64(len(member)); rest > 0 {
		got, err := io.CopyBuffer(h, readerOnly{io.LimitReader(f, rest)}, *buf)
		if err != nil {
			return "", err
		}
		if got != rest {
			return "", fmt.Errorf("%s: %w", archive, io.ErrUnexpectedEOF)
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func sharedExportSum(archive string) (string, error) {
	e, _ := exportSums.LoadOrStore(archive, &exportSum{})
	s := e.(*exportSum)
	s.once.Do(func() {
		if name, ok := cacheName(archive); ok {
			s.sum = name
			return
		}
		s.sum, s.err = exportData(archive)
	})
	return s.sum, s.err
}

func cacheName(archive string) (string, bool) {
	base := filepath.Base(archive)
	name, ok := strings.CutSuffix(base, "-d")
	if !ok || len(name) != 64 || filepath.Base(filepath.Dir(archive)) != name[:2] {
		return "", false
	}
	for _, c := range []byte(name) {
		if c < '0' || c > '9' && c < 'a' || c > 'f' {
			return "", false
		}
	}
	return name, true
}

const serialFiles = 8

func fileSums(files []string) ([]string, error) {
	sums := make([]string, len(files))
	errs := make([]error, len(files))
	if len(files) <= serialFiles {
		for i, f := range files {
			sums[i], errs[i] = fileSum(f)
		}
		return sums, errors.Join(errs...)
	}
	var wg sync.WaitGroup
	sem := make(chan struct{}, runtime.GOMAXPROCS(0))
	for i, f := range files {
		sem <- struct{}{}
		wg.Go(func() {
			defer func() { <-sem }()
			sums[i], errs[i] = fileSum(f)
		})
	}
	wg.Wait()
	return sums, errors.Join(errs...)
}
