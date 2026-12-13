package typed

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"go/types"
	"io"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"

	"golang.org/x/tools/go/gcexportdata"

	"github.com/versatile-sh/vxc/kit/cache"
)

// ExportFiles maps a package ID to the export data file the go command holds for it in its build cache.
type ExportFiles map[string]string

type exportSource struct {
	enabled bool
	files   atomic.Pointer[ExportFiles]
}

func (g *graph) planExports() {
	g.exports.enabled = g.opts.Exports != nil && g.opts.Levers.ExportData && g.opts.Levers.SharedImports && release(g.env.GoVersion) == release(runtime.Version())
}

func (g *graph) exportFiles() ExportFiles {
	s := &g.exports
	if !s.enabled {
		return nil
	}
	if f := s.files.Load(); f != nil {
		return *f
	}
	f := g.opts.Exports()
	if f != nil {
		s.files.Store(&f)
	}
	return f
}

func (n *node) exportable() bool {
	return n.g.exports.enabled && n.mode == modeSig && !n.root && n.immutable()
}

func (n *node) exportOut() cache.Key {
	return sha256.Sum256(append(n.key[:], "export"...))
}

func (n *node) fromExport() bool {
	if !n.exportable() {
		return false
	}
	file := n.g.exportFiles()[n.pkg.ID]
	if file == "" {
		return false
	}
	if _, err := os.Stat(file); err != nil {
		return false
	}
	n.exportFile = file
	if n.keyed() {
		n.out = n.exportOut()
	}
	n.g.loaded.Add(1)
	return true
}

func (n *node) readExport(view map[string]*types.Package) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("%s: export data %s: %v", n.pkg.ID, n.exportFile, r)
		}
	}()
	f, err := os.Open(n.exportFile)
	if err != nil {
		return err
	}
	defer f.Close()
	r, err := exportReader(f)
	if err == nil {
		_, err = gcexportdata.Read(r, n.g.fset, view, n.pkg.Path())
	}
	if err != nil {
		return fmt.Errorf("%s: export data %s: %w", n.pkg.ID, n.exportFile, err)
	}
	return nil
}

const (
	archiveMagic   = "!<arch>\n"
	archiveHeader  = 60
	exportSection  = "$$B\n"
	exportSentinel = "\n$$\n"
)

func exportReader(f io.Reader) (io.Reader, error) {
	br := bufio.NewReaderSize(f, 4096)
	if peek, err := br.Peek(len(archiveMagic)); err != nil || string(peek) != archiveMagic {
		return br, err
	}
	_, _ = br.Discard(len(archiveMagic))
	header := make([]byte, archiveHeader)
	if _, err := io.ReadFull(br, header); err != nil || !bytes.HasPrefix(header, []byte("__.PKGDEF")) {
		return nil, errors.New("the archive does not start with __.PKGDEF")
	}
	left, err := strconv.Atoi(strings.TrimSpace(string(header[48:58])))
	if err != nil {
		return nil, errors.New("the archive header has a bad size")
	}
	for {
		line, err := br.ReadSlice('\n')
		if err != nil {
			return nil, errors.New("the archive has no binary export data section")
		}
		left -= len(line)
		if string(line) == exportSection {
			break
		}
	}
	if left -= len(exportSentinel); left < 0 {
		return nil, errors.New("the archive header has a bad size")
	}
	return &io.LimitedReader{R: br, N: int64(left)}, nil
}
