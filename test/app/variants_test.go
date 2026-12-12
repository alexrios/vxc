package app_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

var importCycleModule = map[string]string{
	"go.mod":          "module example.com/m\n\ngo 1.24\n",
	"p/p.go":          "package p\n\nfunc Base() int { return 1 }\n\nfunc unused() int { return 0 }\n",
	"p/p_test.go":     "package p\n\nfunc Helper() int { return 41 }\n",
	"p/ext_test.go":   "package p_test\n\nimport (\n\t\"testing\"\n\n\t\"example.com/m/dep\"\n\t\"example.com/m/p\"\n)\n\nfunc TestUsesDep(t *testing.T) {\n\tif dep.Sum() != 2 {\n\t\tt.Fatal(\"sum\")\n\t}\n\tif p.Helper()+p.Base() != 42 {\n\t\tt.Fatal(\"helper\")\n\t}\n}\n",
	"dep/dep.go":      "package dep\n\nimport \"example.com/m/p\"\n\nfunc Sum() int { return p.Base() + 1 }\n\nfunc Other() int { return 7 }\n",
	"dep/dep_test.go": "package dep\n\nimport \"testing\"\n\nfunc TestSum(t *testing.T) {\n\tif Sum() != 2 || Other() != 7 {\n\t\tt.Fatal(\"dep\")\n\t}\n}\n",
}

func goTestCSpawns(t *testing.T) (shimDir, logPath string) {
	t.Helper()
	real, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}
	shimDir = t.TempDir()
	logPath = filepath.Join(shimDir, "testc.log")
	script := "#!/bin/sh\n" +
		"if [ \"$1\" = test ] && [ \"$2\" = -c ]; then echo spawn >> '" + logPath + "'; fi\n" +
		"exec '" + real + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(shimDir, "go"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return shimDir, logPath
}

func TestADependencyImportingThePackageUnderTestBuildsWithoutGoTestC(t *testing.T) {
	for _, flags := range [][]string{{"-count=1"}, {"-count=1", "-cover"}, {"-count=1", "-coverpkg=./...", "-covermode=atomic"}} {
		dir := coverRepo(t, importCycleModule)
		shim, logPath := goTestCSpawns(t)
		t.Setenv("PATH", shim+string(os.PathListSeparator)+os.Getenv("PATH"))
		profile := filepath.Join(t.TempDir(), "p.out")
		args := append([]string{"-all", "-build", "native", "-cache", t.TempDir(), "./...", "--"}, flags...)
		if len(flags) > 1 {
			args = append(args, "-coverprofile="+profile)
		}
		code, out, errOut := run(t, dir, args...)
		if code != 0 {
			t.Fatalf("%v: code %d out %q err %q", flags, code, out, errOut)
		}
		if raw, err := os.ReadFile(logPath); err == nil {
			t.Fatalf("%v: go test -c ran %d time(s)", flags, strings.Count(string(raw), "spawn"))
		}
	}
}

func TestVariantBuildMatchesGoTestCoverageOnADependencyThatImportsThePackageUnderTest(t *testing.T) {
	dir := coverRepo(t, importCycleModule)
	for _, flags := range [][]string{{"-cover", "-covermode=set"}, {"-coverpkg=./...", "-covermode=set"}} {
		want := filepath.Join(t.TempDir(), "go.out")
		gc := exec.Command("go", append([]string{"test", "-count=1", "-coverprofile=" + want}, append(flags, "./...")...)...)
		gc.Dir = dir
		goOut, err := gc.CombinedOutput()
		if err != nil {
			t.Fatalf("go test: %v\n%s", err, goOut)
		}
		got := filepath.Join(t.TempDir(), "vx.out")
		code, out, errOut := run(t, dir, append([]string{"-all", "-build", "native", "-cache", t.TempDir(), "./...", "--", "-count=1", "-coverprofile=" + got}, flags...)...)
		if code != 0 {
			t.Fatalf("%v: code %d out %q err %q", flags, code, out, errOut)
		}
		wm, wb := profileParts(t, want)
		gm, gb := profileParts(t, got)
		if wm != gm || strings.Join(wb, "\n") != strings.Join(gb, "\n") {
			t.Fatalf("%v: profiles differ\ngo:\n%s\nvxtest:\n%s", flags, strings.Join(wb, "\n"), strings.Join(gb, "\n"))
		}
		if strings.Join(coverLines(string(goOut)), "\n") != strings.Join(coverLines(out), "\n") {
			t.Fatalf("%v: coverage lines differ: go %v vxtest %v", flags, coverLines(string(goOut)), coverLines(out))
		}
	}
}

var factsModule = map[string]string{
	"go.mod":        "module example.com/m\n\ngo 1.24\n",
	"p/p.go":        "package p\n\nfunc Base() int { return 1 }\n",
	"p/p_test.go":   "package p\n\nimport \"fmt\"\n\nfunc Logf(format string, args ...any) string { return fmt.Sprintf(format, args...) }\n",
	"p/ext_test.go": "package p_test\n\nimport (\n\t\"testing\"\n\n\t\"example.com/m/p\"\n)\n\nfunc TestMisuse(t *testing.T) {\n\t_ = p.Logf(\"%d\", \"x\")\n}\n",
}

func TestVetFactsOfTheTestAugmentedPackageReachItsImporters(t *testing.T) {
	for _, flags := range [][]string{{"-count=1"}, {"-count=1", "-cover"}, {"-count=1", "-coverpkg=./...", "-covermode=atomic"}} {
		dir := coverRepo(t, factsModule)
		gc := exec.Command("go", append([]string{"test"}, append(flags, "./p")...)...)
		gc.Dir = dir
		want, _ := gc.CombinedOutput()
		code, out, errOut := run(t, dir, append([]string{"-all", "-build", "native", "-cache", t.TempDir(), "./p", "--"}, flags...)...)
		got := out + errOut
		if code != 1 || !strings.Contains(string(want), "Logf format %d has arg") || sortedLines(got) != sortedLines(string(want)) {
			t.Fatalf("%v code %d\nvxtest:\n%s\ngo test:\n%s", flags, code, got, want)
		}
	}
}

func chainModule(extra map[string]string) map[string]string {
	m := map[string]string{
		"go.mod":        "module example.com/m\n\ngo 1.24\n",
		"p/p.go":        "package p\n\nfunc Base() int { return 1 }\n\nfunc unused() int { return 0 }\n",
		"p/p_test.go":   "package p\n\nfunc Helper() int { return 41 }\n",
		"p/ext_test.go": "package p_test\n\nimport (\n\t\"testing\"\n\n\t\"example.com/m/a\"\n\t\"example.com/m/p\"\n)\n\nfunc TestChain(t *testing.T) {\n\tif a.Sum() != 4 || p.Helper() != 41 {\n\t\tt.Fatal(\"chain\")\n\t}\n}\n",
		"b/b.go":        "package b\n\nimport \"example.com/m/p\"\n\nfunc Val() int { return p.Base() + 1 }\n\nfunc Spare() int { return 5 }\n",
		"a/a.go":        "package a\n\nimport \"example.com/m/b\"\n\nfunc Sum() int { return b.Val() + 2 }\n\nfunc Spare() int { return 6 }\n",
		"a/a_test.go":   "package a\n\nimport \"testing\"\n\nfunc TestSum(t *testing.T) {\n\tif Sum() != 4 || Spare() != 6 {\n\t\tt.Fatal(\"a\")\n\t}\n}\n",
	}
	for k, v := range extra {
		m[k] = v
	}
	return m
}

var diamondModule = chainModule(map[string]string{
	"c/c.go":      "package c\n\nimport \"example.com/m/p\"\n\nfunc Val() int { return p.Base() + 10 }\n",
	"a/a.go":      "package a\n\nimport (\n\t\"example.com/m/b\"\n\t\"example.com/m/c\"\n)\n\nfunc Sum() int { return b.Val() + c.Val() - 9 }\n\nfunc Spare() int { return 6 }\n",
	"a/a_test.go": "package a\n\nimport \"testing\"\n\nfunc TestSum(t *testing.T) {\n\tif Sum() != 4 || Spare() != 6 {\n\t\tt.Fatal(\"a\")\n\t}\n}\n",
})

func TestVariantChainsAndDiamondsBuildWithoutGoTestCAndMatchGoTestCoverage(t *testing.T) {
	for name, files := range map[string]map[string]string{"chain": chainModule(nil), "diamond": diamondModule} {
		t.Run(name, func(t *testing.T) {
			dir := coverRepo(t, files)
			for _, flags := range [][]string{{"-cover", "-covermode=set"}, {"-coverpkg=./...", "-covermode=set"}} {
				want := filepath.Join(t.TempDir(), "go.out")
				gc := exec.Command("go", append([]string{"test", "-count=1", "-coverprofile=" + want}, append(flags, "./...")...)...)
				gc.Dir = dir
				goOut, err := gc.CombinedOutput()
				if err != nil {
					t.Fatalf("go test: %v\n%s", err, goOut)
				}
				shim, logPath := goTestCSpawns(t)
				t.Setenv("PATH", shim+string(os.PathListSeparator)+os.Getenv("PATH"))
				got := filepath.Join(t.TempDir(), "vx.out")
				code, out, errOut := run(t, dir, append([]string{"-all", "-build", "native", "-cache", t.TempDir(), "./...", "--", "-count=1", "-coverprofile=" + got}, flags...)...)
				if code != 0 {
					t.Fatalf("%v: code %d out %q err %q", flags, code, out, errOut)
				}
				if raw, err := os.ReadFile(logPath); err == nil {
					t.Fatalf("%v: go test -c ran %d time(s)", flags, strings.Count(string(raw), "spawn"))
				}
				wm, wb := profileParts(t, want)
				gm, gb := profileParts(t, got)
				if wm != gm || strings.Join(wb, "\n") != strings.Join(gb, "\n") {
					t.Fatalf("%v: profiles differ\ngo:\n%s\nvxtest:\n%s", flags, strings.Join(wb, "\n"), strings.Join(gb, "\n"))
				}
				if strings.Join(coverLines(string(goOut)), "\n") != strings.Join(coverLines(out), "\n") {
					t.Fatalf("%v: coverage lines differ: go %v vxtest %v", flags, coverLines(string(goOut)), coverLines(out))
				}
			}
		})
	}
}
