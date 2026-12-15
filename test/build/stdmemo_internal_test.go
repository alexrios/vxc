package build

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestTheStandardArchiveKeyFollowsTheSources(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "a.go")
	old := time.Now().Add(-time.Hour)
	write := func(body string, mod time.Time) string {
		t.Helper()
		if err := os.WriteFile(file, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(file, mod, mod); err != nil {
			t.Fatal(err)
		}
		n := &Node{listed: listed{listedVet: listedVet{Dir: dir, GoFiles: []string{"a.go"}}}}
		sums, newest, err := statSums([]*Node{n})
		if err != nil {
			t.Fatal(err)
		}
		if !newest.Equal(mod) {
			t.Fatalf("newest source %v, want %v", newest, mod)
		}
		return sums[0]
	}
	base := write("package a\n", old)
	if write("package a\n", old) != base {
		t.Fatal("an unchanged source must keep the key")
	}
	if write("package a\n\n", old) == base {
		t.Fatal("another size must change the key")
	}
	if write("package b\n", old.Add(time.Second)) == base {
		t.Fatal("another modification time must change the key")
	}
}

func TestARememberedArchiveMustStillExistAndIsRenewed(t *testing.T) {
	file := filepath.Join(t.TempDir(), "net.a")
	now := time.Now().Truncate(time.Second)
	if alive(file, 3, now) {
		t.Fatal("a missing archive is not alive")
	}
	if err := os.WriteFile(file, []byte("abc"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := now.Add(-2 * stdRenewAfter)
	if err := os.Chtimes(file, old, old); err != nil {
		t.Fatal(err)
	}
	if alive(file, 4, now) {
		t.Fatal("an archive of another size is not the remembered one")
	}
	if !alive(file, 3, now) {
		t.Fatal("the archive exists with the recorded size")
	}
	if info, err := os.Stat(file); err != nil || !info.ModTime().Equal(now) {
		t.Fatalf("a used archive must be renewed before go trims it, got %v, %v", info, err)
	}
}

type stdTree struct {
	t    *testing.T
	root string
	s    *schedBatch
}

func (f stdTree) put(name, body string) string {
	f.t.Helper()
	path := filepath.Join(f.root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o700); err != nil {
		f.t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		f.t.Fatal(err)
	}
	return path
}

func (f stdTree) key(in Instrument) string {
	f.t.Helper()
	f.s.c.objs = NewObjects(filepath.Join(f.root, "obj"), time.Now)
	m := f.s.openStdMemo(f.t.Context(), in)
	if m == nil {
		f.t.Fatal("the closure has no memo")
	}
	return m.dir
}

func fakeArchive(body string) string {
	data := "go object linux amd64 go1.27.1\nbuild id \"" + body + "\"\n\n\n$$B\n" + body + "\n$$\n"
	head := "__.PKGDEF       0           0     0     644     "
	return "!<arch>\n" + head + itoaPad(len(data)) + "`\n" + data
}

func itoaPad(n int) string {
	digits := strconv.Itoa(n)
	return digits + strings.Repeat(" ", 10-len(digits))
}

func newStdTree(t *testing.T) stdTree {
	t.Helper()
	f := stdTree{t: t, root: t.TempDir()}
	for _, tool := range []string{"compile", "asm", "cgo"} {
		f.put("goroot/tool/"+tool, "#!/bin/sh\necho "+tool+" version go1.27.1\n")
	}
	cc := f.put("bin/cc", "#!/bin/sh\n")
	f.put("goroot/src/net/net.go", "package net\n")
	f.put("goroot/src/sync/sync.go", "package sync\n")
	node := func(id string, cgo bool) *schedNode {
		n := &Node{listed: listed{ImportPath: id, listedVet: listedVet{Dir: filepath.Join(f.root, "goroot", "src", id), GoFiles: []string{id + ".go"}, Standard: true}}}
		return &schedNode{pkg: n, done: make(chan struct{}), exported: cgo, root: cgo}
	}
	f.s = &schedBatch{nodes: map[string]*schedNode{"net": node("net", true), "sync": node("sync", false)}}
	f.s.env = map[string]string{"GOROOT": filepath.Join(f.root, "goroot"), "GOVERSION": "go1.27.1", "CGO_ENABLED": "1", "CC": cc}
	f.s.c = compiler{tools: filepath.Join(f.root, "goroot", "tool"), env: append(os.Environ(), "GOFLAGS=", "CGO_CFLAGS=")}
	return f
}

func TestTheStandardArchiveKeyFollowsTheWholeConfiguration(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake tools are shell scripts")
	}
	for name, change := range map[string]func(f stdTree, in *Instrument){
		"a source of GOROOT":                     func(f stdTree, _ *Instrument) { f.put("goroot/src/net/net.go", "package net // changed\n") },
		"a header shared by the assembler files": func(f stdTree, _ *Instrument) { f.put("goroot/pkg/include/textflag.h", "#define X 1\n") },
		"another compiler with the same version": func(f stdTree, _ *Instrument) {
			f.put("goroot/tool/compile", "#!/bin/sh\necho compile  version go1.27.1\n")
		},
		"another cgo with the same version": func(f stdTree, _ *Instrument) { f.put("goroot/tool/cgo", "#!/bin/sh\necho cgo  version go1.27.1\n") },
		"the file of the C compiler":        func(f stdTree, _ *Instrument) { f.put("bin/cc", "#!/bin/sh\nexit 0\n") },
		"CC":                                func(f stdTree, _ *Instrument) { f.s.env["CC"] = f.put("bin/cc2", "#!/bin/sh\n") },
		"CGO_ENABLED":                       func(f stdTree, _ *Instrument) { f.s.env["CGO_ENABLED"] = "0" },
		"GOFLAGS":                           func(f stdTree, _ *Instrument) { f.s.c.env = append(f.s.c.env, "GOFLAGS=-tags=netgo") },
		"CGO_CFLAGS":                        func(f stdTree, _ *Instrument) { f.s.c.env = append(f.s.c.env, "CGO_CFLAGS=-O1") },
		"a setting written by go env -w":    func(f stdTree, _ *Instrument) { f.s.env["GOENV"] = f.put("goenv", "CGO_CFLAGS=-O1\n") },
		"GOAMD64":                           func(f stdTree, _ *Instrument) { f.s.env["GOAMD64"] = "v3" },
		"the compile flags":                 func(f stdTree, _ *Instrument) { f.s.c.flags = []string{"-N"} },
		"the build tags":                    func(f stdTree, _ *Instrument) { f.s.c.tags = []string{"netgo"} },
		"which archives go compiles":        func(f stdTree, _ *Instrument) { f.s.nodes["sync"].exported = true },
	} {
		t.Run(name, func(t *testing.T) {
			f := newStdTree(t)
			base := f.key(Instrument{})
			if f.key(Instrument{}) != base {
				t.Fatal("the key of an unchanged configuration moved")
			}
			var in Instrument
			change(f, &in)
			if f.key(in) == base {
				t.Fatal("the archives of another configuration would be reused")
			}
		})
	}
}

func TestRememberedArchivesAreRecalledOnlyWhileEveryOneIsIntact(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake tools are shell scripts")
	}
	for name, tc := range map[string]struct {
		change func(f stdTree, net, memo string)
		want   bool
	}{
		"nothing changed":                 {func(stdTree, string, string) {}, true},
		"go trimmed its archive":          {func(f stdTree, net, _ string) { f.remove(net) }, false},
		"vxtest trimmed its archive":      {func(f stdTree, _, memo string) { f.remove(filepath.Join(memo, "1.a")) }, false},
		"the build that wrote them ended": {func(f stdTree, _, _ string) { f.remove(filepath.Join(f.root, "obj", ".work-1", "sync.a")) }, true},
		"another archive, the same size":  {func(f stdTree, net, _ string) { f.put("cache/net-d", fakeArchive("NET")) }, false},
		"a truncated archive":             {func(f stdTree, net, _ string) { f.put("cache/net-d", fakeArchive("net")[:100]) }, false},
	} {
		t.Run(name, func(t *testing.T) {
			f := newStdTree(t)
			net, syn := f.put("cache/net-d", fakeArchive("net")), f.put("obj/.work-1/sync.a", fakeArchive("sync"))
			f.key(Instrument{})
			m := f.s.openStdMemo(t.Context(), Instrument{})
			f.s.exports = map[string]listed{"net": {Export: net}}
			f.s.nodes["net"].out, f.s.nodes["sync"].out = net, syn
			m.save(t.Context(), f.s, Instrument{})
			if _, err := os.Stat(filepath.Join(m.dir, stdMemoFile)); err != nil {
				t.Fatal(err)
			}
			tc.change(f, net, m.dir)
			again := newStdTree(t)
			again.root, again.s.env, again.s.c, again.s.nodes["net"].pkg, again.s.nodes["sync"].pkg = f.root, f.s.env, f.s.c, f.s.nodes["net"].pkg, f.s.nodes["sync"].pkg
			got := again.s.openStdMemo(t.Context(), Instrument{})
			if got == nil || got.dir != m.dir {
				t.Fatal("the key moved")
			}
			if ok := got.recall(again.s); ok != tc.want {
				t.Fatalf("recalled %v, want %v", ok, tc.want)
			}
			if again.s.nodes["net"].recalled != tc.want {
				t.Fatalf("net settled from the memo: %v, want %v", again.s.nodes["net"].recalled, tc.want)
			}
		})
	}
}

func (f stdTree) remove(path string) {
	f.t.Helper()
	if err := os.Remove(path); err != nil {
		f.t.Fatal(err)
	}
}

func TestOldArchiveSetsAreRemovedAndRecentOnesStay(t *testing.T) {
	parent, now := t.TempDir(), time.Now()
	put := func(name string, age time.Duration) string {
		t.Helper()
		dir := filepath.Join(parent, name)
		if err := os.MkdirAll(dir, 0o750); err != nil {
			t.Fatal(err)
		}
		file := filepath.Join(dir, stdMemoFile)
		if err := os.WriteFile(file, []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(file, now.Add(-age), now.Add(-age)); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	unused := put("unused", unusedFor+time.Hour)
	recent := put("recent", time.Minute)
	var idle []string
	for i := range stdMemoKept + 1 {
		idle = append(idle, put("idle"+strconv.Itoa(i), 2*time.Hour+time.Duration(i)*time.Minute))
	}
	trimStdMemos(parent, now)
	left := func(dir string) bool { _, err := os.Stat(dir); return err == nil }
	if left(unused) || !left(recent) {
		t.Fatalf("unused set left: %v, recent set left: %v", left(unused), left(recent))
	}
	for i, dir := range idle {
		if want := i < stdMemoKept-1; left(dir) != want {
			t.Errorf("idle set %d left: %v, want %v", i, left(dir), want)
		}
	}
}
