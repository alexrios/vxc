package build

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func vetterWithCountingTool(t *testing.T, end string) (v *vetter, path string, release func(), starts func() int) {
	t.Helper()
	v, l := vetterWithFailingTool(t)
	dir := t.TempDir()
	log, gate := filepath.Join(dir, "log"), filepath.Join(dir, "gate")
	script := "#!/bin/sh\necho run >> '" + log + "'\nwhile [ ! -e '" + gate + "' ]; do sleep 0.01; done\n" +
		"for cfg in \"$@\"; do :; done\nout=$(sed -n 's/.*\"VetxOutput\": \"\\(.*\\)\".*/\\1/p' \"$cfg\")\n" + end + "\n"
	v.tool, v.sem = filepath.Join(dir, "vet"), make(chan struct{}, 8)
	if err := os.WriteFile(v.tool, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	starts = func() int {
		raw, _ := os.ReadFile(log)
		return strings.Count(string(raw), "run")
	}
	return v, l.ImportPath, func() {
		if err := os.WriteFile(gate, nil, 0o600); err != nil {
			t.Error(err)
		}
	}, starts
}

func until(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(30 * time.Second); !ok(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("%s did not happen", what)
		}
	}
}

func TestAPackageVettedByTwoCallersAtOnceIsVettedOnce(t *testing.T) {
	for _, c := range []struct {
		name, end string
		finding   bool
	}{{"clean", "echo facts > \"$out\"", false}, {"a finding", "echo 'a.go:1:1: bad'; exit 1", true}} {
		t.Run(c.name, func(t *testing.T) {
			v, path, release, starts := vetterWithCountingTool(t, c.end)
			var wg sync.WaitGroup
			vet := func() {
				_, out, err := v.vet(t.Context(), path, nil, false)
				if _, found := errors.AsType[*VetError](err); found != c.finding || strings.Contains(string(out), "bad") != c.finding {
					t.Errorf("out %q, err %v, want a finding: %v", out, err, c.finding)
				}
			}
			wg.Go(vet)
			until(t, "the first vet", func() bool { return starts() == 1 })
			for range 3 {
				wg.Go(vet)
			}
			release()
			wg.Wait()
			vet()
			if n := starts(); n != 1 {
				t.Errorf("vet ran %d times for one package and one key", n)
			}
		})
	}
}

func TestACallerWhoseVetWasCancelledByAnotherCallerVetsAgain(t *testing.T) {
	v, path, release, starts := vetterWithCountingTool(t, "echo facts > \"$out\"")
	first, cancel := context.WithCancel(t.Context())
	var wg sync.WaitGroup
	wg.Go(func() {
		if _, _, err := v.vet(first, path, nil, false); err == nil {
			t.Error("the cancelled vet succeeded")
		}
	})
	until(t, "the first vet", func() bool { return starts() == 1 })
	wg.Go(func() {
		if got, _, err := v.vet(t.Context(), path, nil, false); err != nil || got.file == "" {
			t.Errorf("got %+v, err %v: want the result of a new vet", got, err)
		}
	})
	cancel()
	until(t, "the second vet", func() bool { return starts() == 2 })
	release()
	wg.Wait()
}

func TestAFindingNamesThePackageOfItsOwnCaller(t *testing.T) {
	v, path, release, _ := vetterWithCountingTool(t, "echo 'a.go:1:1: bad'; exit 1")
	release()
	for _, of := range []string{path, path + " [example.com/p1.test]", path + " [example.com/p2.test]"} {
		l := v.deps[path]
		l.ImportPath = of
		v.deps[of] = l
		_, _, err := v.vet(t.Context(), of, nil, false)
		if f, found := errors.AsType[*VetError](err); !found || f.Package != of {
			t.Errorf("err %v, want a finding of %s", err, of)
		}
	}
}
