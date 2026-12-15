package build

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/versatile-sh/vxc/test/envx"
	"github.com/versatile-sh/vxc/test/recovery"
)

const (
	stdMemoDir    = "std"
	stdMemoFormat = "vxtest std archives 2"
	stdHeadBytes  = 1 << 10
	stdMemoFile   = "archives.json"
	stdMemoKept   = 8
	stdRenewAfter = 30 * time.Minute
	racyFor       = 2 * time.Second
)

var stdMemoEnv = []string{"CC", "CXX", "AR", "FC", "CPATH", "C_INCLUDE_PATH", "CPLUS_INCLUDE_PATH", "LIBRARY_PATH", "COMPILER_PATH", "GCC_EXEC_PREFIX", "PKG_CONFIG", "PKG_CONFIG_PATH", "PKG_CONFIG_LIBDIR", "SDKROOT", "MACOSX_DEPLOYMENT_TARGET"}

type stdArchive struct {
	Path     string
	Size     int64
	Head     string
	Sum      string
	Compiled []string `json:",omitempty"`
}

type stdMemo struct {
	dir      string
	ids      []string
	exported bool
	found    map[string]stdArchive
	vetKey   string
}

func statLine(h interface{ Write([]byte) (int, error) }, path string) (time.Time, error) {
	info, err := os.Stat(path)
	if err != nil {
		return time.Time{}, err
	}
	fmt.Fprintf(h, "%s %d %d\x00", path, info.Size(), info.ModTime().UnixNano())
	return info.ModTime(), nil
}

func (n *Node) sources() []string {
	return abs(n.Dir, slices.Concat(n.GoFiles, n.CgoFiles, n.CFiles, n.CXXFiles, n.HFiles, n.SFiles, n.SysoFiles, n.EmbedFiles))
}

func statSums(nodes []*Node) ([]string, time.Time, error) {
	sums, newest, errs := make([]string, len(nodes)), make([]time.Time, len(nodes)), make([]error, len(nodes))
	each(len(nodes), func(i int) {
		h := sha256.New()
		for _, f := range nodes[i].sources() {
			mod, err := statLine(h, f)
			if err != nil {
				errs[i] = err
				break
			}
			if mod.After(newest[i]) {
				newest[i] = mod
			}
		}
		sums[i] = hex.EncodeToString(h.Sum(nil))
	})
	return sums, slices.MaxFunc(append(newest, time.Time{}), time.Time.Compare), errors.Join(errs...)
}

func (s *schedBatch) openStdMemo(ctx context.Context, in Instrument) *stdMemo {
	if s.c.objs == nil || len(in.Overlay) > 0 || s.env["GOCACHE"] == "off" {
		return nil
	}
	m := &stdMemo{exported: true}
	for _, n := range s.nodes {
		m.exported = m.exported && (!n.root || n.pkg.Standard)
	}
	for id, n := range s.nodes {
		if id != "unsafe" && n.pkg.Standard && (m.exported || !n.exported) {
			m.ids = append(m.ids, id)
		}
	}
	slices.Sort(m.ids)
	if len(m.ids) == 0 {
		return nil
	}
	h := sha256.New()
	fmt.Fprintf(h, "%s\x00%s\x00%s\x00%q\x00%q\x00%s\x00", stdMemoFormat, Format, runtime.Version(), s.c.flags, s.c.tags, s.tagFlag)
	for _, tool := range []string{"compile", "asm"} {
		id, err := s.c.objs.toolID(ctx, s.c.tools, tool, s.c.env)
		if err != nil {
			return nil
		}
		fmt.Fprintf(h, "%s %s\x00", tool, id)
	}
	for _, tool := range []string{"compile", "asm", "cgo"} {
		if _, err := statLine(h, filepath.Join(s.c.tools, tool)); err != nil {
			fmt.Fprintf(h, "no %s\x00", tool)
		}
	}
	for _, k := range toolEnv {
		fmt.Fprintf(h, "%s=%s\x00", k, s.env[k])
	}
	settings, _ := os.ReadFile(filepath.Clean(s.env["GOENV"]))
	fmt.Fprintf(h, "goenv %q\x00", settings)
	var set []string
	for _, e := range s.c.env {
		if name, _, _ := strings.Cut(e, "="); strings.HasPrefix(name, "GO") || strings.HasPrefix(name, "CGO_") || slices.Contains(stdMemoEnv, name) {
			set = append(set, e)
		}
	}
	slices.Sort(set)
	fmt.Fprintf(h, "env %q\x00", set)
	if s.env["CGO_ENABLED"] == "1" {
		for _, word := range strings.Fields(s.env["CC"]) {
			if path, err := envx.LookPath(s.c.env, true, word); err == nil {
				_, _ = statLine(h, path)
			}
		}
	}
	shared, err := filepath.Glob(filepath.Join(s.env["GOROOT"], "pkg", "include", "*"))
	if err != nil {
		return nil
	}
	for _, f := range append(shared, filepath.Join(s.env["GOROOT"], "VERSION"), filepath.Join(s.env["GOROOT"], "go.env")) {
		if _, err := statLine(h, f); err != nil {
			fmt.Fprintf(h, "no %s\x00", f)
		}
	}
	nodes := make([]*Node, len(m.ids))
	for i, id := range m.ids {
		nodes[i] = s.nodes[id].pkg
	}
	sums, newest, err := statSums(nodes)
	if err != nil || s.c.objs.now().Sub(newest) < racyFor {
		return nil
	}
	for i, n := range nodes {
		mapped, err := json.Marshal(n.ImportMap)
		if err != nil {
			return nil
		}
		fmt.Fprintf(h, "%s %v %q %s %s\x00", m.ids[i], s.nodes[m.ids[i]].exported, n.Imports, mapped, sums[i])
	}
	m.dir = filepath.Join(s.c.objs.Dir(), stdMemoDir, hex.EncodeToString(h.Sum(nil)))
	return m
}

func (m *stdMemo) recall(s *schedBatch) bool {
	raw, err := readFile(filepath.Join(m.dir, stdMemoFile))
	if err != nil {
		return false
	}
	found := map[string]stdArchive{}
	if json.Unmarshal(raw, &found) != nil {
		return false
	}
	now := s.c.objs.now()
	for _, id := range m.ids {
		if a, ok := found[id]; !ok || a.Path == "" || a.Sum == "" || a.Head == "" {
			return false
		}
	}
	var lost atomic.Bool
	each(len(m.ids), func(i int) {
		if !lost.Load() && !found[m.ids[i]].intact(now) {
			lost.Store(true)
		}
	})
	if lost.Load() {
		return false
	}
	m.found = found
	exports := map[string]listed{}
	for _, id := range m.ids {
		a, n := found[id], s.nodes[id]
		e := &exportSum{sum: a.Sum}
		e.once.Do(func() {})
		exportSums.LoadOrStore(a.Path, e)
		if n.exported {
			exports[id] = listed{ImportPath: id, Export: a.Path, listedVet: listedVet{CompiledGoFiles: a.Compiled}}
		}
		n.recalled = true
		n.settle(a.Path, nil)
	}
	if m.exported {
		s.exportOnce.Do(func() { s.exports = exports })
	}
	if info, err := os.Stat(filepath.Join(m.dir, stdMemoFile)); err == nil && now.Sub(info.ModTime()) > stdRenewAfter {
		alive(filepath.Join(m.dir, stdMemoFile), -1, now)
		trimStdMemos(filepath.Dir(m.dir), now)
	}
	return true
}

func (a stdArchive) intact(now time.Time) bool {
	if !alive(a.Path, a.Size, now) {
		return false
	}
	if head, err := headSum(a.Path); err != nil || head != a.Head {
		return false
	}
	for _, f := range a.Compiled {
		if filepath.IsAbs(f) && !alive(f, -1, now) {
			return false
		}
	}
	return true
}

func headSum(path string) (string, error) {
	f, err := os.Open(filepath.Clean(path))
	if err != nil {
		return "", err
	}
	defer f.Close()
	var b [stdHeadBytes]byte
	n, err := io.ReadFull(f, b[:])
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		return "", err
	}
	return sumOf(b[:n]), nil
}

func each(n int, do func(i int)) {
	var next atomic.Int64
	var wg sync.WaitGroup
	var g recovery.Guard
	for range min(runtime.GOMAXPROCS(0), 4) {
		wg.Go(func() {
			defer g.Done(func() {})
			for i := int(next.Add(1)) - 1; i < n; i = int(next.Add(1)) - 1 {
				do(i)
			}
		})
	}
	wg.Wait()
	g.Rethrow()
}

func alive(path string, size int64, now time.Time) bool {
	info, err := os.Stat(path)
	if err != nil || size >= 0 && info.Size() != size {
		return false
	}
	if now.Sub(info.ModTime()) > stdRenewAfter {
		_ = os.Chtimes(path, now, now)
	}
	return true
}

func (m *stdMemo) save(ctx context.Context, s *schedBatch, in Instrument) {
	if again := s.openStdMemo(ctx, in); again == nil || again.dir != m.dir {
		return
	}
	parent := filepath.Dir(m.dir)
	if os.MkdirAll(parent, 0o750) != nil {
		return
	}
	work, err := os.MkdirTemp(parent, ".tmp-")
	if err != nil {
		return
	}
	defer os.RemoveAll(work)
	out := make(map[string]stdArchive, len(m.ids))
	for i, id := range m.ids {
		a, err := s.nodes[id].remembered(work, m.dir, strconv.Itoa(i)+".a")
		if err != nil {
			return
		}
		if s.nodes[id].exported {
			a.Compiled = s.exports[id].CompiledGoFiles
		}
		out[id] = a
	}
	raw, err := json.Marshal(out)
	if err != nil || writeFile(filepath.Join(work, stdMemoFile), raw) != nil {
		return
	}
	stale := filepath.Join(work, "stale")
	_ = os.Rename(m.dir, stale)
	if os.Rename(work, m.dir) == nil {
		_ = os.RemoveAll(filepath.Join(m.dir, "stale"))
		trimStdMemos(parent, s.c.objs.now())
	}
}

func (n *schedNode) remembered(work, dir, name string) (stdArchive, error) {
	if n.err != nil || n.out == "" {
		return stdArchive{}, errNoExport
	}
	a := stdArchive{Path: n.out}
	if !n.exported {
		if err := place(n.out, filepath.Join(work, name)); err != nil {
			return a, err
		}
		a.Path = filepath.Join(dir, name)
	}
	info, err := os.Stat(n.out)
	if err != nil {
		return a, err
	}
	a.Size = info.Size()
	if a.Sum, err = sharedExportSum(n.out); err != nil {
		return a, err
	}
	a.Head, err = headSum(n.out)
	return a, err
}

// ArchiveSet is one remembered set of standard library archives: its directory, when a run last used it and its files.
type ArchiveSet struct {
	Dir   string
	Used  time.Time
	Files []os.FileInfo
}

// ArchiveSets lists the remembered sets below the directory of an Objects cache; a file may be one the cache also holds.
func ArchiveSets(objects string) ([]ArchiveSet, error) {
	parent := filepath.Join(objects, stdMemoDir)
	entries, err := os.ReadDir(parent)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []ArchiveSet
	for _, e := range entries {
		set := ArchiveSet{Dir: filepath.Join(parent, e.Name())}
		info, err := os.Stat(filepath.Join(set.Dir, stdMemoFile))
		if err != nil || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		set.Used = info.ModTime()
		files, err := os.ReadDir(set.Dir)
		if err != nil {
			continue
		}
		for _, f := range files {
			if info, err := f.Info(); err == nil {
				set.Files = append(set.Files, info)
			}
		}
		out = append(out, set)
	}
	return out, nil
}

func trimStdMemos(parent string, now time.Time) {
	entries, err := os.ReadDir(parent)
	if err != nil {
		return
	}
	type memo struct {
		dir  string
		used time.Time
	}
	var all []memo
	for _, e := range entries {
		dir := filepath.Join(parent, e.Name())
		if strings.HasPrefix(e.Name(), ".") {
			if info, err := e.Info(); err == nil && now.Sub(info.ModTime()) > tmpFor {
				_ = os.RemoveAll(dir)
			}
			continue
		}
		if info, err := os.Stat(filepath.Join(dir, stdMemoFile)); err == nil {
			all = append(all, memo{dir, info.ModTime()})
		} else {
			_ = os.RemoveAll(dir)
		}
	}
	slices.SortFunc(all, func(a, b memo) int { return b.used.Compare(a.used) })
	for i, m := range all {
		if age := now.Sub(m.used); age > unusedFor || i >= stdMemoKept && age > time.Hour {
			_ = os.RemoveAll(m.dir)
		}
	}
}

func (b *Batch) lostArchive() bool {
	if b == nil || b.sched == nil || b.sched.std == nil {
		return false
	}
	for _, a := range b.sched.std.found {
		if _, err := os.Stat(a.Path); err != nil {
			return true
		}
	}
	return false
}
