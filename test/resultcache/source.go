package resultcache

import (
	"crypto/sha256"
	"encoding"
	"errors"
	"fmt"
	"io"
	"math/bits"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/versatile-sh/vxc/kit/cache"
	"github.com/versatile-sh/vxc/kit/load"
	"github.com/versatile-sh/vxc/test/recovery"
)

// Sources keys a test binary by what goes into it, so a hit needs no build: the salt, standard packages by path,
// module cache ones by version, the others by their Go, C, assembly and embedded files, and with GoMod their go.mod.
type Sources struct {
	ModCache string
	Salt     []string
	LDFlags  string
	GoMod    bool
	Files    *FileHashes
	files    *FileHashes
	mods     sync.Map
}

const (
	hashWorkers = 8
	hashBuffer  = 64 << 10
)

var errFileChanged = errors.New("file changed while it was hashed")

// FileHashes remembers each package directory's hashed files for one run, so every Sources of the run reads them once.
// It must not outlive the run: it never notices a file changing.
type FileHashes struct {
	m sync.Map
}

type fileDigest struct {
	once  sync.Once
	state []byte
	err   error
}

// NewFileHashes returns an empty memo for one run.
func NewFileHashes() *FileHashes { return &FileHashes{} }

func (f *FileHashes) digest(p *load.Package, buf []byte) *fileDigest {
	key := strings.Join(slices.Concat([]string{p.ImportPath, p.Name, p.Dir}, p.GoFiles, []string{"|"}, p.CgoFiles, []string{"|"}, p.TestGoFiles, []string{"|"}, p.XTestGoFiles, []string{"|"}, p.EmbedFiles, []string{"|"}, p.TestEmbedFiles, []string{"|"}, p.XTestEmbeds), "\x00")
	v, _ := f.m.LoadOrStore(key, &fileDigest{})
	d := v.(*fileDigest)
	d.once.Do(func() {
		h := sha256.New()
		fmt.Fprintf(h, "%s\n%s\n", p.ImportPath, p.Name)
		if d.err = hashFiles(h, p, buf); d.err != nil {
			return
		}
		d.state, d.err = h.(encoding.BinaryMarshaler).MarshalBinary()
	})
	return d
}

// Keys returns the key of each test binary in pkgs by the import path it tests; one that links a cgo package a module
// version does not pin, or whose file cannot be read, gets none and is keyed by its bytes.
func (s *Sources) Keys(pkgs []*load.Package) map[string]cache.Key {
	if s.files = s.Files; s.files == nil {
		s.files = NewFileHashes()
	}
	s.mods.Clear()
	var mains []*load.Package
	ids := map[*load.Package]int{}
	var all []*load.Package
	var discover func(q *load.Package)
	discover = func(q *load.Package) {
		if _, ok := ids[q]; ok {
			return
		}
		ids[q] = len(all)
		all = append(all, q)
		for _, i := range q.Imported {
			discover(i)
		}
	}
	for _, p := range pkgs {
		if _, isMain := strings.CutSuffix(p.ImportPath, ".test"); isMain && slices.Equal(p.GoFiles, []string{"_testmain.go"}) {
			mains = append(mains, p)
			for _, i := range p.Imported {
				discover(i)
			}
		}
	}
	hashes := make([]string, len(all))
	bad := make([]bool, len(all))
	s.hashAll(all, hashes, bad)
	order := make([]int, len(all))
	for i := range order {
		order[i] = i
	}
	slices.SortFunc(order, func(a, b int) int { return strings.Compare(hashes[a], hashes[b]) })
	rank := make([]int, len(all))
	for r, id := range order {
		rank[id] = r
	}
	words := (len(all) + 63) / 64
	closure := make([][]uint64, len(all))
	spoiled := make([]bool, len(all))
	var build func(id int)
	build = func(id int) {
		if closure[id] != nil {
			return
		}
		closure[id] = make([]uint64, words)
		spoiled[id] = bad[id]
		for _, i := range all[id].Imported {
			j := ids[i]
			build(j)
			closure[id][rank[j]/64] |= 1 << (rank[j] % 64)
			for w, v := range closure[j] {
				closure[id][w] |= v
			}
			spoiled[id] = spoiled[id] || spoiled[j]
		}
	}
	out := map[string]cache.Key{}
	head := append([]string{"vxtest-src-v1"}, s.Salt...)
	for _, p := range mains {
		tested, _ := strings.CutSuffix(p.ImportPath, ".test")
		set := make([]uint64, words)
		ok := true
		for _, i := range p.Imported {
			j := ids[i]
			build(j)
			set[rank[j]/64] |= 1 << (rank[j] % 64)
			for w, v := range closure[j] {
				set[w] |= v
			}
			ok = ok && !spoiled[j]
		}
		if !ok {
			continue
		}
		parts := slices.Clone(head)
		for w, v := range set {
			for ; v != 0; v &= v - 1 {
				parts = append(parts, hashes[order[w*64+bits.TrailingZeros64(v)]])
			}
		}
		out[tested] = sum(parts...)
	}
	return out
}

func (s *Sources) cgoSpoils(p *load.Package) bool {
	if !p.Cgo || p.Standard {
		return false
	}
	pinned := p.Module != nil && p.Module.Version != "" && s.ModCache != "" && strings.HasPrefix(p.Dir, s.ModCache+string(filepath.Separator))
	return !pinned || linksLibrary(s.LDFlags) || linksSystemLibrary(p)
}

var libcLibraries = map[string]bool{"m": true, "dl": true, "pthread": true, "c": true}

func linksSystemLibrary(p *load.Package) bool {
	for _, name := range p.CgoFiles {
		data, err := os.ReadFile(filepath.Join(p.Dir, name))
		if err != nil {
			return true
		}
		for line := range strings.SplitSeq(string(data), "\n") {
			_, directive, ok := strings.Cut(line, "#cgo")
			if !ok {
				continue
			}
			_, flags, _ := strings.Cut(directive, ":")
			if strings.Contains(directive, "pkg-config") || linksLibrary(flags) {
				return true
			}
		}
	}
	return false
}

func linksLibrary(flags string) bool {
	for _, f := range strings.Fields(flags) {
		if strings.HasPrefix(f, "-framework") {
			return true
		}
		parts := []string{f}
		if rest, ok := strings.CutPrefix(f, "-Wl,"); ok {
			parts = strings.Split(rest, ",")
		}
		for _, part := range parts {
			if lib, ok := strings.CutPrefix(part, "-l"); ok && !libcLibraries[lib] {
				return true
			}
			if filepath.IsAbs(part) && (strings.Contains(part, ".so") || strings.HasSuffix(part, ".a") || strings.HasSuffix(part, ".dylib")) {
				return true
			}
		}
	}
	return false
}

func (s *Sources) hashAll(all []*load.Package, hashes []string, bad []bool) {
	next := make(chan int)
	var wg recovery.Group
	for range min(hashWorkers, runtime.GOMAXPROCS(0), max(len(all), 1)) {
		wg.Spawn(func() {
			buf := make([]byte, hashBuffer)
			for i := range next {
				func() {
					defer wg.Catch()
					bad[i] = true
					h, err := s.pkgHash(all[i], buf)
					hashes[i] = string(h)
					bad[i] = err != nil || all[i].Err != nil || s.cgoSpoils(all[i])
				}()
			}
		})
	}
	for i := range all {
		next <- i
	}
	close(next)
	wg.Wait()
}

func (s *Sources) pkgHash(p *load.Package, buf []byte) ([]byte, error) {
	switch {
	case p.Standard:
		h := sha256.New()
		fmt.Fprintf(h, "%s\n%s\n", p.ImportPath, p.Name)
		return h.Sum(nil), nil
	case p.Module != nil && p.Module.Version != "" && s.ModCache != "" && strings.HasPrefix(p.Dir, s.ModCache+string(filepath.Separator)):
		h := sha256.New()
		fmt.Fprintf(h, "%s\n%s\n", p.ImportPath, p.Name)
		fmt.Fprintf(h, "module %s@%s\n", p.Module.Path, p.Module.Version)
		return h.Sum(nil), nil
	}
	d := s.files.digest(p, buf)
	h := sha256.New()
	if d.err != nil {
		fmt.Fprintf(h, "%s\n%s\n", p.ImportPath, p.Name)
		return h.Sum(nil), d.err
	}
	if err := h.(encoding.BinaryUnmarshaler).UnmarshalBinary(d.state); err != nil {
		return nil, err
	}
	var err error
	if s.GoMod && p.Module != nil && p.Module.Dir != "" {
		err = s.hashGoMod(h, p.Module.Dir)
	}
	return h.Sum(nil), err
}

func (s *Sources) hashGoMod(h io.Writer, dir string) error {
	read, _ := s.mods.LoadOrStore(dir, sync.OnceValues(func() (string, error) {
		raw, err := os.ReadFile(filepath.Join(dir, "go.mod"))
		if err != nil {
			return "", err
		}
		return canonicalMod(raw), nil
	}))
	c, err := read.(func() (string, error))()
	if err != nil {
		return err
	}
	fmt.Fprintf(h, "go.mod %d\n", len(c))
	_, err = io.WriteString(h, c)
	return err
}

// Spawners returns the tested import paths whose test binary links a non-standard package that imports os/exec or
// plugin: what such a run reads through another process or a loaded library is not in its test log.
func Spawners(pkgs []*load.Package) map[string]bool {
	out := map[string]bool{}
	memo := map[*load.Package]bool{}
	var spawns func(q *load.Package) bool
	spawns = func(q *load.Package) bool {
		if v, ok := memo[q]; ok {
			return v
		}
		memo[q] = false
		hit := !q.Standard && (slices.Contains(q.Imports, "os/exec") || slices.Contains(q.Imports, "plugin"))
		for _, i := range q.Imported {
			hit = spawns(i) || hit
		}
		memo[q] = hit
		return hit
	}
	for _, p := range pkgs {
		tested, isMain := strings.CutSuffix(p.ImportPath, ".test")
		if !isMain {
			continue
		}
		for _, i := range p.Imported {
			if spawns(i) {
				out[tested] = true
			}
		}
	}
	return out
}

var buildInputs = map[string]bool{
	".c": true, ".h": true, ".cc": true, ".cpp": true, ".cxx": true, ".hh": true, ".hpp": true, ".hxx": true, ".m": true,
	".s": true, ".S": true, ".sx": true, ".syso": true, ".f": true, ".F": true, ".for": true, ".f90": true, ".swig": true, ".swigcxx": true,
}

func hashFiles(h io.Writer, p *load.Package, buf []byte) error {
	entries, err := os.ReadDir(p.Dir)
	if err != nil {
		return err
	}
	files := slices.Concat(p.GoFiles, p.CgoFiles, p.TestGoFiles, p.XTestGoFiles)
	for _, e := range entries {
		if e.Type().IsRegular() && (buildInputs[filepath.Ext(e.Name())] || filepath.Ext(e.Name()) == ".go") {
			files = append(files, e.Name())
		}
	}
	for _, f := range slices.Concat(p.EmbedFiles, p.TestEmbedFiles, p.XTestEmbeds) {
		files = append(files, filepath.FromSlash(f))
	}
	slices.Sort(files)
	for _, f := range slices.Compact(files) {
		if err := hashFile(h, filepath.Join(p.Dir, f), filepath.ToSlash(f), buf); err != nil {
			return err
		}
	}
	return nil
}

func hashFile(h io.Writer, path, name string, buf []byte) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if _, err := io.WriteString(h, "file "+name+" "+strconv.FormatInt(info.Size(), 10)+"\n"); err != nil {
		return err
	}
	n, err := io.CopyBuffer(h, io.LimitReader(file, info.Size()), buf)
	if err != nil {
		return err
	}
	if n != info.Size() {
		return errFileChanged
	}
	return nil
}
