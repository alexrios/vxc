package build

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func (f stdTree) vetter(id string) *vetter {
	f.t.Helper()
	tool := f.put("goroot/tool/vet", "#!/bin/sh\nfor a; do cfg=$a; done\nout=$(grep -o '\"VetxOutput\": *\"[^\"]*\"' \"$cfg\" | cut -d'\"' -f4)\ngrep '\"ID\"' \"$cfg\" > \"$out\"\n")
	vet := filepath.Join(f.root, "vet")
	if err := os.MkdirAll(vet, 0o750); err != nil {
		f.t.Fatal(err)
	}
	deps := map[string]listed{}
	for path, n := range f.s.nodes {
		deps[path] = n.pkg.listed
	}
	v := &vetter{cfg: Vet{Dir: vet, Now: time.Now}, tool: tool, id: id, goVersion: "go1.27.1", env: os.Environ(), deps: deps, sem: make(chan struct{}, 2), facts: map[string]func() factResult{}}
	v.export = func(name string, _ listed) string { return f.s.nodes[name].out }
	return v
}

func (f stdTree) next() stdTree {
	f.t.Helper()
	again := newStdTree(f.t)
	again.root, again.s.env, again.s.c = f.root, f.s.env, f.s.c
	for id, n := range f.s.nodes {
		again.s.nodes[id].pkg = n.pkg
	}
	again.s.std = again.s.openStdMemo(f.t.Context(), Instrument{})
	if again.s.std == nil || !again.s.std.recall(again.s) {
		f.t.Fatal("the archives are not recalled")
	}
	return again
}

func rememberedStdVet(t *testing.T) (stdTree, map[string]vetx) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake tools are shell scripts")
	}
	f := newStdTree(t)
	f.s.nodes["net"].pkg.IgnoredGoFiles = []string{"net_windows.go"}
	f.s.nodes["net"].pkg.Imports = []string{"sync"}
	f.put("goroot/src/net/net_windows.go", "package net\n")
	f.key(Instrument{})
	net, syn := f.put("cache/net-d", fakeArchive("net")), f.put("obj/.work-1/sync.a", fakeArchive("sync"))
	m := f.s.openStdMemo(t.Context(), Instrument{})
	f.s.exports = map[string]listed{"net": {Export: net}}
	f.s.nodes["net"].out, f.s.nodes["sync"].out = net, syn
	m.save(t.Context(), f.s, Instrument{})
	first := f.next()
	v := first.vetter("vet 1")
	first.s.recallStdVet(v)
	want := map[string]vetx{}
	for id := range first.s.nodes {
		got, err := v.factsOf(t.Context(), id)
		if err != nil || got.file == "" {
			t.Fatalf("facts of %s: %+v, %v", id, got, err)
		}
		want[id] = got
	}
	if len(v.computed) != 2 {
		t.Fatalf("the first run computed %d facts, want 2", len(v.computed))
	}
	first.s.saveStdVet(v)
	return f, want
}

func TestTheVetFactsOfTheStandardLibraryAreRecalledAsTheyWereComputed(t *testing.T) {
	f, want := rememberedStdVet(t)
	again := f.next()
	v := again.vetter("vet 1")
	again.s.recallStdVet(v)
	for id, w := range want {
		got, err := v.factsOf(t.Context(), id)
		if err != nil || got != w {
			t.Errorf("facts of %s: %+v, %v, want %+v", id, got, err, w)
		}
	}
	if len(v.computed) != 0 {
		t.Fatalf("%d facts were computed again", len(v.computed))
	}
}

func TestTheVetFactsOfTheStandardLibraryAreNotRecalledAfterAChange(t *testing.T) {
	for name, change := range map[string]func(f stdTree, want map[string]vetx) (id string){
		"another vet tool": func(stdTree, map[string]vetx) string { return "vet 2" },
		"a file other systems build": func(f stdTree, _ map[string]vetx) string {
			f.put("goroot/src/net/net_windows.go", "package net // changed\n")
			return "vet 1"
		},
		"other vet flags": func(f stdTree, _ map[string]vetx) string {
			was := factFlags
			f.t.Cleanup(func() { factFlags = was })
			factFlags = []string{"-printf", "-other"}
			return "vet 1"
		},
		"another archive": func(f stdTree, _ map[string]vetx) string {
			f.remove(filepath.Join(f.root, "cache", "net-d"))
			again := newStdTree(f.t)
			again.root, again.s.env, again.s.c = f.root, f.s.env, f.s.c
			for id, n := range f.s.nodes {
				again.s.nodes[id].pkg = n.pkg
			}
			net := f.put("cache/net2-d", fakeArchive("net2"))
			m := again.s.openStdMemo(f.t.Context(), Instrument{})
			again.s.exports = map[string]listed{"net": {Export: net}}
			again.s.nodes["net"].out, again.s.nodes["sync"].out = net, f.put("obj/.work-2/sync.a", fakeArchive("sync"))
			was, err := os.ReadFile(filepath.Join(m.dir, stdVetFile))
			if err != nil {
				f.t.Fatal(err)
			}
			m.save(f.t.Context(), again.s, Instrument{})
			if err := os.WriteFile(filepath.Join(m.dir, stdVetFile), was, 0o600); err != nil {
				f.t.Fatal(err)
			}
			return "vet 1"
		},
		"go or vxtest trimmed a fact": func(f stdTree, want map[string]vetx) string {
			f.remove(want["sync"].file)
			return "vet 1"
		},
		"a truncated fact": func(f stdTree, want map[string]vetx) string {
			if err := os.Truncate(want["sync"].file, 1); err != nil {
				f.t.Fatal(err)
			}
			return "vet 1"
		},
	} {
		t.Run(name, func(t *testing.T) {
			f, want := rememberedStdVet(t)
			id := change(f, want)
			again := f.next()
			v := again.vetter(id)
			again.s.recallStdVet(v)
			if len(v.facts) != 0 {
				t.Fatalf("%d facts of another configuration are reused", len(v.facts))
			}
		})
	}
}

func TestAFactThatVanishesAfterItsRecallIsComputedAgain(t *testing.T) {
	f, want := rememberedStdVet(t)
	again := f.next()
	v := again.vetter("vet 1")
	again.s.recallStdVet(v)
	f.remove(want["sync"].file)
	l := again.s.nodes["net"].pkg.listed
	if !v.forgetVanished(l, map[string]vetx{"sync": want["sync"]}) {
		t.Fatal("the loss went unseen")
	}
	got, err := v.factsOf(t.Context(), "sync")
	if err != nil || got != want["sync"] {
		t.Fatalf("facts %+v, %v, want %+v", got, err, want["sync"])
	}
	if raw, err := os.ReadFile(got.file); err != nil || !strings.Contains(string(raw), "sync") {
		t.Fatalf("the fact was not written again: %q, %v", raw, err)
	}
}
