package optionparity

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/txtar"

	"github.com/versatile-sh/vxc/bench/conformance"
)

func TestDefaultsRequireOneInjectedIssuesBlock(t *testing.T) {
	const header = "version: \"2\"\n"
	for _, config := range []string{header, header + uncappedIssues + uncappedIssues} {
		files := []txtar.File{
			{Name: ".golangci.yml", Data: []byte(config)},
			{Name: DefaultsFile, Data: []byte("exit: 0\n")},
		}
		if err := checkDefaults(files, false); err == nil {
			t.Errorf("accepted config %q", config)
		}
	}
}

func TestRecordDefaultsRequiresThreeMatchingColdRuns(t *testing.T) {
	inv, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, fault := range []string{"stable", "flaky"} {
		t.Run(fault, func(t *testing.T) {
			dir, before := refreshFixture(t, fault)
			path := filepath.Join(dir, "scenarios", "goconst", "a.txtar")
			raw := bytes.Replace(before[path], []byte(uncappedIssues), []byte(uncappedIssues+"output:\n  formats:\n    checkstyle:\n      path: stdout\n"), 1)
			if err := os.WriteFile(path, raw, 0o600); err != nil {
				t.Fatal(err)
			}
			t.Setenv("RUN_LOG", filepath.Join(dir, "runs"))
			rec := &Recorder{Dir: dir, Workers: 1, Log: io.Discard, Env: os.Environ()}
			miss, err := rec.recordDefaults(t.Context(), inv, []string{"goconst"})
			if err != nil {
				t.Fatal(err)
			}
			runs, err := os.ReadFile(os.Getenv("RUN_LOG"))
			if err != nil || string(runs) != "xxx" {
				t.Fatalf("cold runs = %q, want xxx: %v", runs, err)
			}
			got, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			a := txtar.Parse(got)
			if err := checkDefaults(a.Files, false); (err != nil) != (fault == "flaky") {
				t.Fatalf("coverage: %v", err)
			}
			if fault == "flaky" {
				if !bytes.Equal(raw, got) || len(miss) != 1 || miss[0].Point != "@defaults/a" || !strings.Contains(miss[0].Reason, "not deterministic") {
					t.Fatalf("unstable output stored or not reported: %v\n%s", miss, got)
				}
				if err := checkDefaults(a.Files, true); err != nil {
					t.Fatal(err)
				}
				return
			}
			if len(miss) != 0 || !bytes.Equal(got, append(raw, []byte("-- @defaults --\nexit: 1\na.go:1:1: found (goconst)\n")...)) {
				t.Fatalf("unexpected recording: %v\n%s", miss, got)
			}
			if err := checkDefaults(a.Files, true); err == nil {
				t.Fatal("accepted a stale allowlist entry")
			}
			if err := rec.Refresh(t.Context(), inv, nil); err != nil {
				t.Fatal(err)
			}
			if got, err := os.ReadFile(path); err != nil || !bytes.Contains(got, []byte("-- @defaults --\nexit: 1\n")) {
				t.Fatalf("refresh lost the defaults recording: %v\n%s", err, got)
			}
		})
	}
}

func TestReplayDefaultsUsesTheOriginalSettingsAndItsOwnScope(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "vxlint")
	if err := os.WriteFile(bin, []byte(`#!/bin/sh
grep -q '^issues:' .golangci.yml && exit 0
grep -q 'enable: \[goconst\]' .golangci.yml && echo capped
exit 0
`), 0o700); err != nil {
		t.Fatal(err)
	}
	l := Linter{Name: "goconst", Section: "linters"}
	s := &conformance.Scenario{Files: []txtar.File{
		{Name: ".golangci.yml", Data: []byte(Config(l, Extra{}, nil))},
		{Name: RecordedFile, Data: []byte("exit: 0\n")},
		{Name: BaseConfig, Data: []byte(uncappedIssues)},
		{Name: BaseFile, Data: []byte("exit: 0\n")},
		{Name: DefaultsFile, Data: []byte("exit: 0\n")},
	}}
	g := gate{vxlint: bin, shim: filepath.Join(dir, "golangci-lint"), env: os.Environ()}
	diffs, fail, crash := g.replay(t, l, s)
	if fail != "" || crash != "" || len(diffs) != 1 || diffs[0].Key() != "@defaults/stdout" || diffs[0].Got != "capped\n" {
		t.Fatalf("replay: %v, %s, %s", diffs, fail, crash)
	}
	path := filepath.Join(dir, "known.txt")
	if err := os.WriteFile(path, []byte("goconst a @defaults/stdout="+diffs[0].Pin()+" #test: defaults\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ws, err := ReadWaivers(path)
	if err != nil || len(ws) != 1 || len(Judge(diffs, &ws[0])) != 0 {
		t.Fatalf("defaults scope: %v, %v", ws, err)
	}
}
