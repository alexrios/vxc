package app

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/versatile-sh/vxc/kit/load"
)

func TestGoBuildsNeverRunAtTheSameTime(t *testing.T) {
	bin, log := t.TempDir(), filepath.Join(t.TempDir(), "overlap")
	busy := filepath.Join(t.TempDir(), "busy")
	script := "#!/bin/sh\nif ! mkdir " + busy + " 2>/dev/null; then echo overlap >> " + log + "; exit 0; fi\nsleep 0.2\nrmdir " + busy + "\n"
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("VXC_DEBUG", "")
	t.Setenv("VXTEST_ACTIONGRAPH", "")
	dir := t.TempDir()
	pkgs := []*load.Package{{ImportPath: "m/a"}}
	pr := &printer{w: io.Discard, pkgs: pkgs, outs: make([]outcome, 1), ready: make([]bool, 1), order: []int{0}}
	var wg sync.WaitGroup
	for i := range 3 {
		wg.Go(func() {
			_, _ = compileTests(context.Background(), dir, options{build: "go"}, goFlags{}, nil, filepath.Join(dir, strings.Repeat("d", i+1)), pkgs, nil, false)
		})
	}
	wg.Go(func() {
		runBare(context.Background(), dir, options{build: "go"}, goFlags{}, pkgs, []int{0}, pr, io.Discard)
	})
	wg.Wait()
	if b, _ := os.ReadFile(log); len(b) > 0 {
		t.Fatalf("%d go builds ran next to another one and compiled the shared dependencies again", strings.Count(string(b), "overlap"))
	}
}
