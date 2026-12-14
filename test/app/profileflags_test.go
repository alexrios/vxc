package app_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

var benchModule = map[string]string{
	"go.mod":      "module example.com/m\n\ngo 1.24\n",
	"a/a.go":      "package a\n\nfunc Add(a, b int) int { return a + b }\n",
	"b/b.go":      "package b\n",
	"b/b_test.go": "package b\n\nimport \"testing\"\n\nfunc TestB(t *testing.T) {}\n",
	"a/a_test.go": `package a

import "testing"

func TestAdd(t *testing.T) {
	if Add(1, 2) != 3 {
		t.Fatal("add")
	}
}

func BenchmarkAdd(b *testing.B) {
	for i := 0; i < b.N; i++ {
		_ = Add(1, i)
	}
}

func FuzzAdd(f *testing.F) {
	f.Add(1, 2)
	f.Fuzz(func(t *testing.T, x, y int) {
		if Add(x, y) != x+y {
			t.Fatal("add")
		}
	})
}
`,
}

var benchNoise = regexp.MustCompile(`[0-9.]+ ns/op|[0-9]+ B/op|[0-9]+ allocs/op|cpu: .*|-[0-9]+\s|[0-9.]+s\b|[ \t]+`)

func normalizeBench(s string) string {
	var keep []string
	for _, l := range strings.Split(s, "\n") {
		if strings.HasPrefix(l, "vxtest:") || strings.HasPrefix(l, "fuzz:") {
			continue
		}
		keep = append(keep, benchNoise.ReplaceAllString(l, " "))
	}
	return strings.Join(keep, "\n")
}

func goTestOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("go", append([]string{"test"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go test %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func TestBenchOutputMatchesGoTestExceptTimings(t *testing.T) {
	dir := coverRepo(t, benchModule)
	for _, flags := range [][]string{
		{"-count=1", "-run=^$", "-bench=.", "-benchtime=3x", "-benchmem"},
		{"-count=1", "-bench=Add", "-benchtime=2x"},
		{"-count=1", "-v", "-bench=Add", "-benchtime=2x"},
	} {
		want := goTestOut(t, dir, append(append([]string{}, flags...), "./a")...)
		_, got, errOut := run(t, dir, append([]string{"-all", "-build", "native", "-cache", t.TempDir(), "./a", "--"}, flags...)...)
		if normalizeBench(got) != normalizeBench(want) {
			t.Fatalf("flags %v\nvxtest:\n%s\ngo test:\n%s\nerr %q", flags, got, want, errOut)
		}
	}
}

func TestProfileFlagsWriteParsableFilesNextToTheKeptTestBinary(t *testing.T) {
	for _, name := range []string{"cpuprofile", "memprofile", "blockprofile", "mutexprofile"} {
		dir := coverRepo(t, benchModule)
		file := name[:len(name)-len("profile")] + ".prof"
		code, _, errOut := run(t, dir, "-all", "-build", "native", "-cache", t.TempDir(), "./a", "--", "-count=1", "-bench=Add", "-benchtime=200000x", "-"+name+"="+file)
		if code != 0 {
			t.Fatalf("%s: code %d err %q", name, code, errOut)
		}
		for _, f := range []string{file, "a.test"} {
			if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
		}
		top := exec.Command("go", "tool", "pprof", "-top", filepath.Join(dir, file))
		if out, err := top.CombinedOutput(); err != nil {
			t.Fatalf("%s: pprof: %v\n%s", name, err, out)
		}
	}
}

func TestTraceFileIsWrittenWithoutAKeptTestBinary(t *testing.T) {
	dir := coverRepo(t, benchModule)
	code, _, errOut := run(t, dir, "-all", "-build", "native", "-cache", t.TempDir(), "./a", "--", "-count=1", "-trace=t.out")
	if code != 0 {
		t.Fatalf("code %d err %q", code, errOut)
	}
	if fi, err := os.Stat(filepath.Join(dir, "t.out")); err != nil || fi.Size() == 0 {
		t.Fatalf("trace %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "a.test")); err == nil {
		t.Fatal("trace kept a test binary")
	}
}

func goShim(t *testing.T, only ...string) string {
	t.Helper()
	real, err := exec.LookPath("go")
	if err != nil {
		t.Fatal("go is required: ", err)
	}
	shim, log := t.TempDir(), filepath.Join(t.TempDir(), "go.log")
	record := "echo \"$@\" >> " + log
	if len(only) > 0 {
		var cases []string
		for _, d := range only {
			if resolved, err := filepath.EvalSymlinks(d); err == nil {
				cases = append(cases, strconv.Quote(resolved), strconv.Quote(resolved+"/")+"*")
			}
			cases = append(cases, strconv.Quote(d), strconv.Quote(d+"/")+"*")
		}
		record = "case \"$PWD\" in " + strings.Join(cases, "|") + ") " + record + " ;; esac"
	}
	script := "#!/bin/sh\n" + record + "\nexec " + real + " \"$@\"\n"
	if err := os.WriteFile(filepath.Join(shim, "go"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", shim+string(os.PathListSeparator)+os.Getenv("PATH"))
	return log
}

func TestSeveralPackagesWithASingleTargetFlagFailAsGoTestDoesWithoutSpawningIt(t *testing.T) {
	dir := coverRepo(t, benchModule)
	log := goShim(t, dir)
	for _, flag := range []string{"-cpuprofile=c.prof", "-memprofile=m.prof", "-blockprofile=b.prof", "-mutexprofile=x.prof", "-trace=t.out", "-fuzz=FuzzAdd", "-cpuprofile=c.prof -trace=t.out"} {
		args := strings.Fields(flag)
		oracle := exec.Command("go", append([]string{"test", "-count=1"}, append(args, "./...")...)...)
		oracle.Dir = dir
		var want bytes.Buffer
		oracle.Stderr = &want
		wantCode := 0
		if err := oracle.Run(); err != nil {
			wantCode = oracle.ProcessState.ExitCode()
		}
		before, _ := os.ReadFile(log)
		code, _, errOut := run(t, dir, slices.Concat([]string{"-all", "-build", "native", "-cache", t.TempDir(), "./..."}, []string{"--", "-count=1"}, args)...)
		if code != wantCode || !strings.Contains(errOut, want.String()) {
			t.Errorf("%s: code %d err %q, go test: code %d err %q", flag, code, errOut, wantCode, want.String())
		}
		after, _ := os.ReadFile(log)
		for line := range strings.Lines(strings.TrimPrefix(string(after), string(before))) {
			if strings.HasPrefix(line, "test ") {
				t.Errorf("%s: spawned go test: %q", flag, line)
			}
		}
	}
}

func TestFuzzRunsTheSeedCorpusAndFuzzesNatively(t *testing.T) {
	dir := coverRepo(t, benchModule)
	code, out, errOut := run(t, dir, "-all", "-build", "native", "-cache", t.TempDir(), "./a", "--", "-count=1", "-run=^$", "-fuzz=FuzzAdd", "-fuzztime=50x")
	if code != 0 || !strings.Contains(out, "ok  \texample.com/m/a") || strings.Contains(out, "% of statements") {
		t.Fatalf("code %d out %q err %q", code, out, errOut)
	}
}

var failingFuzz = map[string]string{
	"go.mod": "module example.com/m\n\ngo 1.24\n",
	"a/a.go": "package a\n\nfunc Bad(s string) bool { return len(s) > 3 && s[0] == 0x42 && s[1] == 0x41 && s[2] == 0x44 }\n",
	"a/a_test.go": `package a

import "testing"

func FuzzX(f *testing.F) {
	f.Add("hello")
	f.Fuzz(func(t *testing.T, s string) {
		if Bad(s) {
			t.Fatalf("bad %q", s)
		}
	})
}

func FuzzY(f *testing.F) {
	f.Add("y")
	f.Fuzz(func(t *testing.T, s string) {})
}
`,
}

func TestFailingFuzzWritesTheSameCorpusFileAndOutputAsGoTest(t *testing.T) {
	flags := []string{"-count=1", "-run=^$", "-fuzz=FuzzX", "-fuzztime=60s"}
	goDir := coverRepo(t, failingFuzz)
	gc := exec.Command("go", append([]string{"test"}, append(flags, "./a")...)...)
	gc.Dir = goDir
	want, _ := gc.CombinedOutput()
	vxDir := coverRepo(t, failingFuzz)
	code, got, _ := run(t, vxDir, append([]string{"-all", "-build", "native", "-cache", t.TempDir(), "./a", "--"}, flags...)...)
	if code != 1 || normalizeFuzzFailure(got) != normalizeFuzzFailure(string(want)) {
		t.Fatalf("code %d\nvxtest:\n%s\ngo test:\n%s", code, got, want)
	}
	wantFiles, _ := filepath.Glob(filepath.Join(goDir, "a/testdata/fuzz/FuzzX/*"))
	gotFiles, _ := filepath.Glob(filepath.Join(vxDir, "a/testdata/fuzz/FuzzX/*"))
	if len(wantFiles) != 1 || len(gotFiles) != 1 || filepath.Base(wantFiles[0]) != filepath.Base(gotFiles[0]) {
		t.Fatalf("corpus files go %v vxtest %v", wantFiles, gotFiles)
	}
	a, _ := os.ReadFile(wantFiles[0])
	b, _ := os.ReadFile(gotFiles[0])
	if string(a) != string(b) {
		t.Fatalf("corpus content go %q vxtest %q", a, b)
	}
	if !strings.Contains(got, "Failing input written to testdata/fuzz/FuzzX/") || !strings.Contains(got, "go test -run=FuzzX/") {
		t.Fatalf("missing failure lines: %s", got)
	}
	replay := exec.Command("go", "test", "-count=1", "-run=FuzzX", "./a")
	replay.Dir = vxDir
	wantReplay, _ := replay.CombinedOutput()
	code, gotReplay, _ := run(t, vxDir, "-all", "-build", "native", "-cache", t.TempDir(), "./a", "--", "-count=1", "-run=FuzzX")
	if code != 1 || normalizeFuzzFailure(strings.TrimSuffix(gotReplay, "FAIL\n")) != normalizeFuzzFailure(strings.TrimSuffix(string(wantReplay), "FAIL\n")) {
		t.Fatalf("replay code %d\nvxtest:\n%s\ngo test:\n%s", code, gotReplay, wantReplay)
	}
}

func TestFuzzPatternMatchingSeveralTargetsFailsLikeGoTest(t *testing.T) {
	dir := coverRepo(t, failingFuzz)
	flags := []string{"-count=1", "-run=^$", "-fuzz=Fuzz", "-fuzztime=1x"}
	gc := exec.Command("go", append([]string{"test"}, append(flags, "./a")...)...)
	gc.Dir = dir
	want, _ := gc.CombinedOutput()
	code, got, _ := run(t, dir, append([]string{"-all", "-build", "native", "-cache", t.TempDir(), "./a", "--"}, flags...)...)
	if code != 1 || normalizeFuzzFailure(got) != normalizeFuzzFailure(string(want)) || !strings.Contains(got, "-fuzz matches more than one fuzz test") {
		t.Fatalf("code %d\nvxtest:\n%s\ngo test:\n%s", code, got, want)
	}
}

func normalizeFuzzFailure(s string) string {
	var keep []string
	for _, l := range strings.Split(s, "\n") {
		if strings.HasPrefix(l, "vxtest:") || strings.HasPrefix(l, "fuzz:") {
			continue
		}
		keep = append(keep, regexp.MustCompile(`[0-9.]+s`).ReplaceAllString(l, "T"))
	}
	return strings.Join(keep, "\n")
}

func TestKeptTestBinaryIsNamedAndPlacedLikeGoTest(t *testing.T) {
	files := map[string]string{
		"go.mod":    "module example.com/m/v2\n\ngo 1.24\n",
		"a.go":      "package m\n\nfunc Add(a, b int) int { return a + b }\n",
		"a_test.go": "package m\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) {\n\tif Add(1, 2) != 3 {\n\t\tt.Fatal(\"add\")\n\t}\n}\n",
	}
	layout := func(dir string) string {
		var got []string
		_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() && !strings.HasPrefix(p, filepath.Join(dir, ".git")) {
				rel, _ := filepath.Rel(dir, p)
				got = append(got, rel)
			}
			return nil
		})
		slices.Sort(got)
		return strings.Join(got, ",")
	}
	flags := []string{"-count=1", "-cpuprofile=cpu.prof", "-outputdir=out"}
	goDir := coverRepo(t, files)
	if err := os.Mkdir(filepath.Join(goDir, "out"), 0o755); err != nil {
		t.Fatal(err)
	}
	gc := exec.Command("go", append([]string{"test"}, append(flags, ".")...)...)
	gc.Dir = goDir
	if out, err := gc.CombinedOutput(); err != nil {
		t.Fatalf("go test: %v\n%s", err, out)
	}
	vxDir := coverRepo(t, files)
	if err := os.Mkdir(filepath.Join(vxDir, "out"), 0o755); err != nil {
		t.Fatal(err)
	}
	if code, out, errOut := run(t, vxDir, append([]string{"-all", "-build", "native", "-cache", t.TempDir(), ".", "--"}, flags...)...); code != 0 {
		t.Fatalf("code %d out %q err %q", code, out, errOut)
	}
	if layout(goDir) != layout(vxDir) || !strings.Contains(layout(vxDir), "m.test") {
		t.Fatalf("files go %s vxtest %s", layout(goDir), layout(vxDir))
	}
}

var vetFinding = map[string]string{
	"go.mod":      "module example.com/m\n\ngo 1.24\n",
	"a/a.go":      "package a\n\nimport \"fmt\"\n\nfunc Show() string { return fmt.Sprintf(\"%d\", \"x\") }\n",
	"a/a_test.go": "package a\n\nimport \"testing\"\n\nfunc TestShow(t *testing.T) { _ = Show() }\n\nfunc FuzzShow(f *testing.F) {\n\tf.Add(1)\n\tf.Fuzz(func(t *testing.T, n int) {})\n}\n",
}

func TestCoverAndFuzzBuildsVetTheSourcesLikeGoTest(t *testing.T) {
	for _, flags := range [][]string{
		{"-count=1", "-cover"},
		{"-count=1", "-coverpkg=./...", "-covermode=atomic"},
		{"-count=1", "-run=^$", "-fuzz=FuzzShow", "-fuzztime=1x"},
	} {
		dir := coverRepo(t, vetFinding)
		gc := exec.Command("go", append([]string{"test"}, append(flags, "./a")...)...)
		gc.Dir = dir
		want, _ := gc.CombinedOutput()
		code, out, errOut := run(t, dir, append([]string{"-all", "-build", "native", "-cache", t.TempDir(), "./a", "--"}, flags...)...)
		got := out + errOut
		if code != 1 || !strings.Contains(got, "a.go:5") || sortedLines(got) != sortedLines(string(want)) {
			t.Fatalf("flags %v code %d\nvxtest:\n%s\ngo test:\n%s", flags, code, got, want)
		}
	}
}

func TestBenchFlagsAreNotCachedAndInvalidValuesFailLikeGoTest(t *testing.T) {
	dir := coverRepo(t, benchModule)
	cache := t.TempDir()
	for i := 0; i < 2; i++ {
		code, out, errOut := run(t, dir, "-all", "-build", "native", "-cache", cache, "./a", "--", "-bench=Add", "-benchtime=2x")
		if code != 0 || strings.Contains(out, "(cached)") {
			t.Fatalf("run %d: code %d out %q err %q", i, code, out, errOut)
		}
	}
	if code, _, _ := run(t, dir, "-all", "-build", "native", "-cache", cache, "./a", "--", "-bench=Add", "-benchtime=0x"); code == 0 {
		t.Fatal("benchtime=0x accepted")
	}
}

func sortedLines(s string) string {
	lines := strings.Split(normalizeFuzzFailure(s), "\n")
	slices.Sort(lines)
	return strings.Join(lines, "\n")
}

func TestEditingAFuzzCorpusFileInvalidatesACachedRun(t *testing.T) {
	dir := coverRepo(t, benchModule)
	corpus := filepath.Join(dir, "a/testdata/fuzz/FuzzAdd")
	if err := os.MkdirAll(corpus, 0o755); err != nil {
		t.Fatal(err)
	}
	seed := filepath.Join(corpus, "seed")
	if err := os.WriteFile(seed, []byte("go test fuzz v1\nint(1)\nint(2)\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cache := t.TempDir()
	args := []string{"-all", "-build", "native", "-cache", cache, "./a", "--"}
	if code, out, errOut := run(t, dir, args...); code != 0 || strings.Contains(out, "(cached)") {
		t.Fatalf("first run: code %d out %q err %q", code, out, errOut)
	}
	if code, out, _ := run(t, dir, args...); code != 0 || !strings.Contains(out, "(cached)") {
		t.Fatalf("second run must be cached: code %d out %q", code, out)
	}
	if err := os.WriteFile(seed, []byte("go test fuzz v1\nint(3)\nint(4)\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, out, errOut := run(t, dir, args...); code != 0 || strings.Contains(out, "(cached)") {
		t.Fatalf("edited corpus must rerun: code %d out %q err %q", code, out, errOut)
	}
}

func TestAFailedVetIsNeverCachedAndFailsAgain(t *testing.T) {
	dir := coverRepo(t, vetFinding)
	cache := t.TempDir()
	for i := 0; i < 3; i++ {
		code, out, errOut := run(t, dir, "-all", "-build", "native", "-cache", cache, "./a", "--", "-count=1")
		if code != 1 || strings.Contains(out+errOut, "(cached)") || !strings.Contains(out+errOut, "a.go:5") {
			t.Fatalf("run %d: code %d out %q err %q", i, code, out, errOut)
		}
	}
	code, out, errOut := run(t, dir, "-all", "-build", "native", "-cache", cache, "./a", "--")
	if code != 1 || strings.Contains(out+errOut, "(cached)") {
		t.Fatalf("without -count=1: code %d out %q err %q", code, out, errOut)
	}
}
