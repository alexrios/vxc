package optionparity

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/tools/txtar"
)

const fakePeer = `#!/bin/sh
[ "$1" = run ] || exit 9
cat out.txt
case "$(cat fault.txt)" in
stable|flaky)
  if ! grep -q '^issues:' .golangci.yml; then
    case "$*" in *--max-*|*--output.text*) exit 8 ;; esac
    grep -q '^output:' .golangci.yml || exit 8
    mkdir "$GOLANGCI_LINT_CACHE" || exit 8
    printf x >> "$RUN_LOG"
    if [ "$(cat fault.txt)" = flaky ] && [ "$(cat "$RUN_LOG")" = xxx ]; then echo changed >&2; fi
  fi ;;
crash) echo 'panic: injected' >&2 ;;
signal) kill -KILL $$ ;;
sleep) exec sleep 30 ;;
marker) printf -- '-- @base/stderr --\nafter\n' >&2 ;;
error) echo 'level=error msg="new"' >&2 ;;
warn) echo 'level=warning msg="kept"' >&2 ;;
esac
exit 1
`

func refreshFixture(t *testing.T, faults ...string) (string, map[string][]byte) {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "golangci-lint"), []byte(fakePeer), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "scenarios", "goconst"), 0o750); err != nil {
		t.Fatal(err)
	}
	before := map[string][]byte{}
	for i, fault := range faults {
		a := &txtar.Archive{Files: []txtar.File{
			{Name: ".golangci.yml", Data: []byte("version: \"2\"\n" + uncappedIssues)},
			{Name: "out.txt", Data: []byte("a.go:1:1: found (goconst)\n")},
			{Name: "fault.txt", Data: []byte(fault + "\n")},
			{Name: RecordedFile, Data: []byte("exit: 1\na.go:1:1: found (goconst)\n")},
			{Name: RecordedFile + StderrSuffix, Data: []byte("level=warning msg=\"old\"\n")},
			{Name: BaseConfig, Data: []byte("version: \"2\"\n" + uncappedIssues)},
			{Name: BaseFile, Data: []byte("exit: 1\na.go:1:1: found (goconst)\n")},
		}}
		path := filepath.Join(dir, "scenarios", "goconst", string(rune('a'+i))+".txtar")
		before[path] = txtar.Format(a)
		if err := os.WriteFile(path, before[path], 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir, before
}

func TestRefreshKeepsEveryRecordingWhenARunFails(t *testing.T) {
	inv, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	defer func(d time.Duration) { PeerTimeout = d }(PeerTimeout)
	PeerTimeout = 2 * time.Second
	for _, fault := range []string{"crash", "signal", "sleep", "marker", "error"} {
		t.Run(fault, func(t *testing.T) {
			dir, before := refreshFixture(t, "warn", fault, "warn")
			rec := &Recorder{Dir: dir, Workers: 3, Log: io.Discard, Env: os.Environ()}
			err := rec.Refresh(context.Background(), inv, nil)
			if err == nil {
				t.Fatalf("Refresh accepted a golangci-lint run that %s", fault)
			}
			for path, want := range before {
				got, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(got, want) {
					t.Errorf("%s rewritten although a run failed (%v):\n%s", filepath.Base(path), err, got)
				}
			}
			ents, _ := os.ReadDir(filepath.Join(dir, "scenarios", "goconst"))
			if len(ents) != len(before) {
				t.Errorf("%d files left in the scenario folder, want %d", len(ents), len(before))
			}
		})
	}
}

func TestRefreshRewritesStderrOnceEveryRunSucceeds(t *testing.T) {
	inv, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	dir, before := refreshFixture(t, "warn", "warn")
	rec := &Recorder{Dir: dir, Workers: 2, Log: io.Discard, Env: os.Environ()}
	if err := rec.Refresh(context.Background(), inv, nil); err != nil {
		t.Fatal(err)
	}
	for path := range before {
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if n := strings.Count(string(got), "level=warning msg=\"kept\"\n"); n != 2 || strings.Contains(string(got), "old") {
			t.Errorf("%s: want the new stderr on both sides and the old one gone:\n%s", filepath.Base(path), got)
		}
	}
}

func TestRefreshRefusesALinterOutsideTheInventoryBeforeRunning(t *testing.T) {
	inv, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	dir, before := refreshFixture(t, "warn")
	if err := os.MkdirAll(filepath.Join(dir, "scenarios", "nosuchlinter"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "scenarios", "nosuchlinter", "z.txtar"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	rec := &Recorder{Dir: dir, Workers: 2, Log: io.Discard, Env: os.Environ()}
	if err := rec.Refresh(context.Background(), inv, nil); err == nil || !strings.Contains(err.Error(), "not in the inventory") {
		t.Fatalf("Refresh: %v, want the unknown linter refused", err)
	}
	for path, want := range before {
		if got, _ := os.ReadFile(path); !bytes.Equal(got, want) {
			t.Errorf("%s rewritten although Refresh failed", filepath.Base(path))
		}
	}
}
