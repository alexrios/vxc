package app_test

import (
	"crypto/sha256"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func keptSums(t *testing.T, goCache string) map[string][32]byte {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(goCache, "vxtest", "bin", "*", "*"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no kept test binary under the go build cache: %v %v", files, err)
	}
	sums := map[string][32]byte{}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		sums[filepath.Base(f)] = sha256.Sum256(raw)
	}
	return sums
}

func TestKeptTestBinariesLiveInTheGoBuildCacheAndASecondFreshResultCacheLinksNothing(t *testing.T) {
	dir := coverRepo(t, map[string]string{
		"go.mod":      "module example.com/m\n\ngo 1.24\n",
		"a/a.go":      "package a\n\nfunc A() int { return 1 }\n",
		"a/a_test.go": "package a\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {\n\tif A() != 1 {\n\t\tt.Fatal()\n\t}\n}\n",
	})
	t.Setenv("VXTEST_BINARY_CACHE", "")
	goCache := t.TempDir()
	t.Setenv("GOCACHE", goCache)
	args := func(cache string) []string {
		return []string{"-all", "-build", "native", "-cache", cache, "./...", "--", "-count=1"}
	}
	firstCache := t.TempDir()
	if code, out, errOut := run(t, dir, args(firstCache)...); code != 0 {
		t.Fatalf("first run: code %d out %q err %q", code, out, errOut)
	}
	first := keptSums(t, goCache)
	if _, err := os.Stat(filepath.Join(firstCache, "bin")); err == nil {
		t.Fatal("kept binaries were written to the result cache directory")
	}
	code, out, errOut := run(t, dir, args(t.TempDir())...)
	if code != 0 || !linkedNothing.MatchString(errOut) {
		t.Fatalf("second run with another fresh result cache must link nothing: code %d out %q err %q", code, out, errOut)
	}
	second := keptSums(t, goCache)
	for name, sum := range first {
		if second[name] != sum {
			t.Fatalf("kept binary %s changed under the second run", name)
		}
	}
	freshCache := t.TempDir()
	t.Setenv("GOCACHE", freshCache)
	if code, out, errOut := run(t, dir, args(t.TempDir())...); code != 0 {
		t.Fatalf("fresh link: code %d out %q err %q", code, out, errOut)
	}
	for name, sum := range keptSums(t, freshCache) {
		if first[name] != sum {
			t.Fatalf("a fresh link of %s is not byte-identical to the kept binary", name)
		}
	}
}

func TestAVetErrorFailsLikeGoTestOnEveryRunAndKeepsNoBinary(t *testing.T) {
	eachVetEngine(t, func(t *testing.T, _ string) {
		t.Helper()
		aVetErrorFailsLikeGoTestOnEveryRunAndKeepsNoBinary(t)
	})
}

func aVetErrorFailsLikeGoTestOnEveryRunAndKeepsNoBinary(t *testing.T) {
	t.Helper()
	dir := coverRepo(t, map[string]string{
		"go.mod":      "module example.com/m\n\ngo 1.24\n",
		"a/a.go":      "package a\n\nfunc A() int { return 1 }\n",
		"a/a_test.go": "package a\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {\n\tt.Logf(\"%d\", \"not a number\")\n\tif A() != 1 {\n\t\tt.Fatal()\n\t}\n}\n",
	})
	t.Setenv("VXTEST_BINARY_CACHE", "")
	goCache := t.TempDir()
	t.Setenv("GOCACHE", goCache)
	cmd := exec.CommandContext(t.Context(), "go", "test", "-count=1", "./...")
	cmd.Dir = dir
	want, werr := cmd.CombinedOutput()
	if werr == nil {
		t.Fatalf("go test must fail on the vet error: %s", want)
	}
	if vetLines(string(want)) == "" {
		t.Fatalf("go test printed no vet diagnostic: %s", want)
	}
	for i := range 2 {
		code, out, errOut := run(t, dir, "-all", "-build", "native", "-cache", t.TempDir(), "./...", "--", "-count=1")
		if code != cmd.ProcessState.ExitCode() || vetLines(out+errOut) != vetLines(string(want)) {
			t.Fatalf("run %d: code %d, want %d\nvxtest:\n%s\ngo test:\n%s", i+1, code, cmd.ProcessState.ExitCode(), out+errOut, want)
		}
		if kept, _ := filepath.Glob(filepath.Join(goCache, "vxtest", "bin", "*", "*")); len(kept) != 0 {
			t.Fatalf("run %d: a binary was kept for a package that fails vet: %v", i+1, kept)
		}
	}
}

func vetLines(s string) string {
	var keep []string
	for l := range strings.SplitSeq(s, "\n") {
		if strings.Contains(l, "a_test.go") || strings.HasPrefix(l, "# ") {
			keep = append(keep, l)
		}
	}
	return strings.Join(keep, "\n")
}

func TestAnExternalTestPackageVetFailureIsPrintedBesideThePackagesOwn(t *testing.T) {
	eachVetEngine(t, func(t *testing.T, _ string) {
		t.Helper()
		anExternalTestPackageVetFailureIsPrintedBesideThePackagesOwn(t)
	})
}

func anExternalTestPackageVetFailureIsPrintedBesideThePackagesOwn(t *testing.T) {
	t.Helper()
	dir := coverRepo(t, map[string]string{
		"go.mod":        "module example.com/m\n\ngo 1.24\n",
		"a/a.go":        "package a\n\nfunc A(x int) bool { return x == 1 || x == 1 }\n",
		"a/a_test.go":   "package a\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {\n\t_ = A(1)\n}\n",
		"a/ext_test.go": "package a_test\n\nfunc ExampleNoSuchIdent() {}\n",
	})
	t.Setenv("VXTEST_BINARY_CACHE", "")
	t.Setenv("GOCACHE", t.TempDir())
	cmd := exec.CommandContext(t.Context(), "go", "test", "-count=1", "-run", "XXX", "./...")
	cmd.Dir = dir
	want, werr := cmd.CombinedOutput()
	if werr == nil || !strings.Contains(string(want), "refers to unknown identifier") || !strings.Contains(string(want), "redundant or") {
		t.Fatalf("go test must print both vet failures: %s", want)
	}
	for _, engine := range []string{"go"} {
		code, out, errOut := run(t, dir, "-all", "-build", "native", "-vet", "on", "-vet-engine", engine, "-cache", t.TempDir(), "./...", "--", "-count=1", "-run", "XXX")
		got := out + errOut
		if code != cmd.ProcessState.ExitCode() || !strings.Contains(got, "refers to unknown identifier") || !strings.Contains(got, "redundant or") {
			t.Fatalf("engine %s: code %d, want %d\nvxtest:\n%s\ngo test:\n%s", engine, code, cmd.ProcessState.ExitCode(), got, want)
		}
	}
}
