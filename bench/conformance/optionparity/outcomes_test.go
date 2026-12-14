package optionparity

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/txtar"

	"github.com/versatile-sh/vxc/bench/conformance"
)

func findings(blocks ...string) Result {
	return Result{Exit: 1, Stdout: strings.Join(blocks, "") + fmt.Sprintf("%d issues:\n* goconst: %d\n", len(blocks), len(blocks))}
}

func TestDefaultsOutcomeRequiresThreeValidRuns(t *testing.T) {
	l := Linter{Name: "goconst", Section: "linters"}
	const (
		a = "a.go:1:1: found (goconst)\n"
		b = "a.go:2:1: found (goconst)\n"
		c = "a.go:3:1: found (goconst)\n"
		d = "a.go:4:1: found (goconst)\n"
	)
	files := encode(RecordedFile, findings(a, b, c, d))
	first := findings(a, b, c)
	stable := [3]Result{first, first, first}
	if got, err := defaultsResult(l, files, stable); err != nil || !Same(got, first) {
		t.Fatalf("stable runs: %+v, %v", got, err)
	}
	runs := [3]Result{first, findings(b, c, d), first}
	got, err := defaultsResult(l, files, runs)
	if err != nil || got.Exit != 1 || got.Stdout != outcomeMarker+"3 issues:\n* goconst: 3\n" {
		t.Fatalf("outcome: %+v, %v", got, err)
	}
	if again, err := defaultsResult(l, append(files, encode(DefaultsFile, got)...), stable); err != nil || !Same(again, got) {
		t.Fatalf("existing rule changed on coincidentally identical runs: %+v, %v", again, err)
	}
	for _, bad := range []Result{
		findings(a, b), findings(a, a, b), findings(b, a, c), findings(a, b, c, d),
		findings(a, b, "a.go:5:1: found (goconst)\n"),
		{Exit: 0, Stdout: first.Stdout}, {Exit: 1, Stdout: first.Stdout, Stderr: "changed\n"},
		{Exit: 1, Stdout: first.Stdout + "\n"},
	} {
		runs[2] = bad
		if _, err := defaultsResult(l, files, runs); !errors.Is(err, errUnstableDefaults) {
			t.Errorf("accepted invalid third run %+v: %v", bad, err)
		}
	}
}

func TestReplayDefaultsChecksKeptIssues(t *testing.T) {
	const (
		a = "a.go:1:1: found (goconst)\nx\n^\n"
		b = "a.go:2:1: found (goconst)\n"
		c = "a.go:3:1: found (goconst)\n"
		d = "a.go:4:1: found (goconst)\n"
		e = "a.go:5:1: other (goconst)\n"
		f = "a.go:5:2: alternative (goconst)\n"
	)
	l := Linter{Name: "goconst", Section: "linters"}
	files := []txtar.File{
		{Name: ".golangci.yml", Data: []byte(Config(l, Extra{}, nil))},
		{Name: BaseConfig, Data: []byte(uncappedIssues)},
		{Name: "all", Data: []byte(findings(a, b, c, d, e, f).Stdout)},
	}
	files = append(files, encode(RecordedFile, findings(a, b, c, d, e, f))...)
	files = append(files, encode(BaseFile, findings(a, b, c, d, e, f))...)
	want, err := defaultsResult(l, files, [3]Result{findings(a, b, c, e), findings(b, c, d, f), findings(a, c, d, e)})
	if err != nil {
		t.Fatal(err)
	}
	files = append(files, encode(DefaultsFile, want)...)
	dir := t.TempDir()
	g := gate{vxlint: filepath.Join(dir, "vxlint"), shim: filepath.Join(dir, "golangci-lint"), env: os.Environ()}
	if err := os.WriteFile(g.vxlint, []byte(`#!/bin/sh
if grep -q '^issues:' .golangci.yml; then cat all; else cat kept; fi
exit 1
`), 0o700); err != nil {
		t.Fatal(err)
	}
	for name, got := range map[string]Result{
		"valid":             findings(a, b, d, f),
		"wrong text counts": findings(a, b, c, d),
		"same line twice":   findings(a, b, e, f),
		"changed source":    findings(strings.Replace(a, "x", "y", 1), b, d, f),
		"marker as output":  want,
	} {
		t.Run(name, func(t *testing.T) {
			s := &conformance.Scenario{Files: append(files, txtar.File{Name: "kept", Data: []byte(got.Stdout)})}
			diffs, fail, crash := g.replay(t, l, s)
			if fail != "" || crash != "" {
				t.Fatalf("replay: %s %s", fail, crash)
			}
			if name == "valid" {
				if len(diffs) != 0 {
					t.Fatal(diffs)
				}
			} else if len(diffs) != 1 || diffs[0].Key() != "@defaults/stdout" || diffs[0].Got != got.Stdout || len(Judge(diffs, nil)) != 1 {
				t.Fatalf("invalid set did not fail the defaults scope: %v", diffs)
			}
		})
	}
}

func TestDefaultsOutcomeAppliesLinterLimitLast(t *testing.T) {
	var blocks []string
	for i := 1; i <= 51; i++ {
		blocks = append(blocks, fmt.Sprintf("a.go:%d:1: found %d (goconst)\n", i, i))
	}
	issues, err := defaultCandidates(encode(RecordedFile, findings(blocks...)), "goconst")
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []int{49, 50, 51} {
		if _, err := defaultOutcome(issues, "goconst", findings(blocks[51-n:]...).Stdout); (err == nil) != (n == 50) {
			t.Errorf("kept %d of 51 issues: %v", n, err)
		}
	}
}
