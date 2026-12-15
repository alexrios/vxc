package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func vxlintAt(t *testing.T, exe, id, self string) (starts string) {
	t.Helper()
	starts = filepath.Join(t.TempDir(), "starts")
	script := fmt.Sprintf("#!/bin/sh\necho x >>%s\necho '%d %s %s'\n", starts, vetProtocol, id, self)
	if err := os.WriteFile(exe+".new", []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(exe+".new", exe); err != nil {
		t.Fatal(err)
	}
	return starts
}

func startsOf(t *testing.T, file string) int {
	t.Helper()
	raw, err := os.ReadFile(file)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return strings.Count(string(raw), "x")
}

func laterClock(t *testing.T) {
	t.Helper()
	old := vxlintClock
	vxlintClock = func() time.Time { return time.Now().Add(time.Hour) }
	t.Cleanup(func() { vxlintClock = old })
}

func TestTheIdentityOfVxlintIsRememberedUntilItsExecutableChanges(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "vxlint")
	o := options{cache: t.TempDir()}
	first := vxlintAt(t, exe, "one", exe)
	laterClock(t)
	for range 3 {
		if id, err := o.checkVxlintProtocol(t.Context(), exe); err != nil || id != "one" {
			t.Fatalf("%q %v", id, err)
		}
	}
	if n := startsOf(t, first); n != 1 {
		t.Errorf("vxlint was started %d times for three runs, want 1", n)
	}
	second := vxlintAt(t, exe, "two", exe)
	if id, err := o.checkVxlintProtocol(t.Context(), exe); err != nil || id != "two" || startsOf(t, second) != 1 {
		t.Errorf("after an upgrade: %q %v", id, err)
	}
	o.cache = ""
	if _, err := o.checkVxlintProtocol(t.Context(), exe); err != nil || startsOf(t, second) != 2 {
		t.Errorf("without a cache vxlint is asked each time: %v, %d starts", err, startsOf(t, second))
	}
}

func TestAShimIsAskedOnEachRun(t *testing.T) {
	dir := t.TempDir()
	shim, target := filepath.Join(dir, "vxlint"), filepath.Join(dir, "vxlint-v1")
	if err := os.WriteFile(target, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	starts := vxlintAt(t, shim, "one", target)
	laterClock(t)
	o := options{cache: t.TempDir()}
	for range 2 {
		if _, err := o.checkVxlintProtocol(t.Context(), shim); err != nil {
			t.Fatal(err)
		}
	}
	if n := startsOf(t, starts); n != 2 {
		t.Errorf("a wrapper that stands for another executable was asked %d times in two runs: an upgrade behind it would go unseen", n)
	}
}
