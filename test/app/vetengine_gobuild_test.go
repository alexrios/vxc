package app_test

import (
	"bytes"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

var goBuildVetFixtures = map[string]map[string]string{
	"printf in a package and its tests": {
		"a/a.go":      "package a\n\nimport \"fmt\"\n\nfunc A() int { fmt.Printf(\"%d\", \"s\"); return 1 }\n",
		"a/a_test.go": "package a\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) { t.Logf(\"%d\", \"x\") }\n",
		"b/b.go":      "package b\n\nfunc B() int { return 1 }\n",
		"b/b_test.go": "package b\n\nimport \"testing\"\n\nfunc TestB(t *testing.T) {\n\tif B() != 1 {\n\t\tt.Fatal()\n\t}\n}\n",
	},
	"external test package": {
		"a/a.go":      "package a\n\nfunc A() int { return 1 }\n",
		"a/x_test.go": "package a_test\n\nimport (\n\t\"testing\"\n\n\t\"example.com/m/a\"\n)\n\nfunc TestX(t *testing.T) { t.Errorf(\"%s\", a.A()) }\n",
		"b/b.go":      "package b\n\nfunc B() int { return 1 }\n",
		"b/b_test.go": "package b\n\nimport \"testing\"\n\nfunc TestB(t *testing.T) {}\n",
	},
	"several analyzers":       vetFixtures["several analyzers"],
	"wrapper in a dependency": vetFixtures["wrapper in a dependency"],
	"clean":                   vetFixtures["clean"],
}

type goRun struct {
	code        int
	out, errOut string
}

func goTestFull(t *testing.T, dir string, args ...string) goRun {
	t.Helper()
	var out, errOut bytes.Buffer
	cmd := exec.CommandContext(t.Context(), "go", append([]string{"test", "-count=1"}, args...)...)
	cmd.Dir, cmd.Stdout, cmd.Stderr = dir, &out, &errOut
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}
	return goRun{cmd.ProcessState.ExitCode(), out.String(), errOut.String()}
}

func vetBlocks(s string) []string {
	var blocks []string
	for l := range strings.Lines(s) {
		if strings.HasPrefix(l, "vxtest:") {
			continue
		}
		if strings.HasPrefix(l, "# ") && !strings.HasPrefix(l, "# [") {
			blocks = append(blocks, "")
		}
		if len(blocks) == 0 {
			blocks = append(blocks, "")
		}
		blocks[len(blocks)-1] += l
	}
	slices.Sort(blocks)
	return blocks
}

func goCallLog(t *testing.T) string {
	t.Helper()
	real, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	log := filepath.Join(dir, "calls")
	script := "#!/bin/sh\necho \"$*\" >> '" + log + "'\nexec '" + real + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(dir, "go"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return log
}

func TestTheVxlintVetEngineUnderBuildGoPrintsWhatGoTestPrintsWithoutRunningGoVet(t *testing.T) {
	exe, err := vxlintBinary()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("VXTEST_VXLINT", exe)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("GOCACHE", t.TempDir())
	calls := goCallLog(t)
	for name, files := range goBuildVetFixtures {
		for _, flags := range [][]string{nil, {"-json"}} {
			t.Run(name+" "+strings.Join(flags, ""), func(t *testing.T) {
				dir := vetFixture(t, copyFiles(files))
				freshVxtestCaches(t)
				want := goTestFull(t, dir, append(slices.Clone(flags), "./...")...)
				_ = os.Remove(calls)
				code, out, errOut := run(t, dir, slices.Concat([]string{"-all", "-build", "go", "-vet-engine", "vxlint", "-cache", t.TempDir(), "./...", "--", "-count=1"}, flags)...)
				if code != want.code {
					t.Fatalf("exit %d, want %d\nstdout %s\nstderr %s", code, want.code, out, errOut)
				}
				if len(flags) == 0 {
					if w, g := goTestTimes.ReplaceAllString(want.out, "T"), goTestTimes.ReplaceAllString(out, "T"); w != g {
						t.Fatalf("stdout\n%s\nwant\n%s", g, w)
					}
				} else if w, g := normalizeEvents(t, want.out), normalizeEvents(t, out); !maps.Equal(w, g) {
					t.Fatalf("events\n%v\nwant\n%v", g, w)
				}
				if w, g := vetBlocks(want.errOut), vetBlocks(errOut); !slices.Equal(w, g) {
					t.Fatalf("stderr\n%q\nwant\n%q", g, w)
				}
				log, _ := os.ReadFile(calls)
				for l := range strings.Lines(string(log)) {
					if strings.HasPrefix(l, "vet") || strings.HasPrefix(l, "test") && !strings.Contains(l, "-vet=off") && !strings.Contains(l, " env") {
						t.Fatalf("go ran with vet on: %q in\n%s", l, log)
					}
				}
			})
		}
	}
}

func TestTheVxlintVetEngineUnderBuildGoKeepsItsFactsInTheGoCache(t *testing.T) {
	exe, err := vxlintBinary()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("VXTEST_VXLINT", exe)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	goCache := t.TempDir()
	t.Setenv("GOCACHE", goCache)
	for name, files := range goBuildVetFixtures {
		dir := vetFixture(t, copyFiles(files))
		run(t, dir, "-all", "-build", "go", "-vet-engine", "vxlint", "-cache", t.TempDir(), "./...", "--", "-count=1")
		entries, err := os.ReadDir(filepath.Join(goCache, "vxtest", "vetfacts"))
		if err != nil || len(entries) == 0 {
			t.Fatalf("%s: the worker wrote no facts under $GOCACHE/vxtest/vetfacts (%v): a restored go cache would not carry them", name, err)
		}
		return
	}
}
