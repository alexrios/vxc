package app_test

import (
	"slices"

	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/test/app"
)

const vetModule = "module example.com/m\n\ngo 1.22\n"

func vetCase(body, imports string) map[string]string {
	return map[string]string{
		"go.mod":      vetModule,
		"a/a.go":      "package a\n\n" + imports + "\n" + body + "\n",
		"a/a_test.go": "package a\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {}\n",
	}
}

var goTestAnalyzers = []struct {
	name  string
	files map[string]string
	want  string
}{
	{"atomic", vetCase("func A() int32 { var x int32; x = atomic.AddInt32(&x, 1); return x }", `import "sync/atomic"`), "direct assignment to atomic value"},
	{"bools", vetCase("func A(x int) bool { return x == 1 || x == 1 }", ""), "redundant or"},
	{"buildtag", map[string]string{"go.mod": vetModule, "a/a.go": "package a\n\n// +build ignore\n\nfunc A() {}\n", "a/a_test.go": "package a\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {}\n"}, "+build"},
	{"errorsas", vetCase("func A(err error) { var t struct{}; _ = errors.As(err, t) }", `import "errors"`), "second argument to errors.As"},
	{"ifaceassert", vetCase("func A(r io.Reader) { _ = r.(interface{ Read() }) }", `import "io"`), "impossible type assertion"},
	{"nilfunc", vetCase("func f() {}\n\nfunc A() bool { return f == nil }", ""), "comparison of function f == nil"},
	{"printf", vetCase("func A() string { return fmt.Sprintf(\"%d\", \"x\") }", `import "fmt"`), "wrong type"},
	{"slog", vetCase("func A() { slog.Info(\"m\", \"k\") }", `import "log/slog"`), "missing a final value"},
	{"stdversion", vetCase("func A() []int { return slices.Collect(slices.Values([]int{1})) }", `import "slices"`), "requires go1.23"},
	{"stringintconv", vetCase("func A(x int) string { return string(x) }", ""), "conversion from int"},
	{"tests", map[string]string{"go.mod": vetModule, "a/a.go": "package a\n", "a/a_test.go": "package a\n\nimport \"testing\"\n\nfunc Testfoo(t *testing.T) {}\n"}, "Testfoo has malformed name"},
}

var notRunByGoTest = []struct {
	name  string
	files map[string]string
}{
	{"shadow", vetCase("func f() (int, error) { return 0, nil }\n\nfunc A() error {\n\tvar err error\n\tif true {\n\t\t_, err := f()\n\t\t_ = err\n\t}\n\treturn err\n}", "")},
	{"unreachable", vetCase("func A() int {\n\treturn 1\n\tpanic(\"x\")\n}", "")},
	{"unsafeptr", vetCase("func A(p uintptr) unsafe.Pointer { return unsafe.Pointer(p) }", `import "unsafe"`)},
	{"copylocks", vetCase("func A(m sync.Mutex) {}", `import "sync"`)},
	{"loopclosure", vetCase("func A() {\n\tfor i := 0; i < 2; i++ {\n\t\tgo func() { _ = i }()\n\t}\n}", "")},
}

var parityMinors = []string{"1.25", "1.26", "1.27"}

func toolchainRoot(t *testing.T, minor string) string {
	t.Helper()
	ask := func(env []string, args ...string) (string, error) {
		cmd := exec.CommandContext(t.Context(), "go", args...)
		cmd.Dir, cmd.Env = t.TempDir(), append(os.Environ(), env...)
		out, err := cmd.Output()
		return strings.TrimSpace(string(out)), err
	}
	if cur, err := ask(nil, "env", "GOVERSION"); err == nil && strings.HasPrefix(cur, "go"+minor+".") {
		root, err := ask(nil, "env", "GOROOT")
		if err != nil {
			t.Fatal(err)
		}
		return root
	}
	list, err := ask([]string{"GOFLAGS=-mod=mod", "GOWORK=off"}, "list", "-m", "-versions", "golang.org/toolchain")
	var version string
	for _, v := range strings.Fields(list) {
		if rest, ok := strings.CutPrefix(v, "v0.0.1-go"+minor+"."); ok && strings.HasSuffix(rest, ".linux-amd64") && err == nil {
			version = "go" + minor + "." + strings.TrimSuffix(rest, ".linux-amd64")
		}
	}
	if version == "" {
		if testing.Short() {
			t.Skipf("go%s skipped: no toolchain version found (%v)", minor, err)
		}
		t.Fatalf("go%s: no toolchain version found (%v)", minor, err)
	}
	root, err := ask([]string{"GOTOOLCHAIN=" + version, "GOFLAGS=", "GOWORK=off"}, "env", "GOROOT")
	if err != nil {
		if testing.Short() {
			t.Skipf("go%s skipped: toolchain %s cannot be fetched: %v", minor, version, err)
		}
		t.Fatalf("go%s: toolchain %s cannot be fetched: %v", minor, version, err)
	}
	return root
}

func forEachMinor(t *testing.T, fn func(t *testing.T)) {
	t.Helper()
	if testing.Short() {
		t.Skip("runs three Go toolchains")
	}
	if _, err := vxlintBinary(); err != nil {
		t.Fatal(err)
	}
	for _, minor := range parityMinors {
		t.Run("go"+minor, func(t *testing.T) {
			root := toolchainRoot(t, minor)
			exe, err := vxlintBinary()
			if err != nil {
				t.Fatal(err)
			}
			t.Setenv("VXTEST_VXLINT", exe)
			t.Setenv("XDG_CACHE_HOME", t.TempDir())
			t.Setenv("PATH", filepath.Join(root, "bin")+string(os.PathListSeparator)+os.Getenv("PATH"))
			t.Setenv("GOROOT", root)
			t.Setenv("GOTOOLCHAIN", "local")
			fn(t)
		})
	}
}

func freshVxtestCaches(t *testing.T) {
	t.Helper()
	for _, name := range []string{"VXTEST_VET_CACHE", "VXTEST_VETFACT_CACHE", "VXTEST_OBJECT_CACHE", "VXTEST_BINARY_CACHE"} {
		t.Setenv(name, t.TempDir())
	}
}

func goTest(t *testing.T, dir string, args ...string) (int, string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "go", append([]string{"test", "-count=1"}, args...)...)
	cmd.Dir = dir
	out, _ := cmd.CombinedOutput()
	return cmd.ProcessState.ExitCode(), string(out)
}

func TestTheVxlintVetEngineRunsTheAnalyzersGoTestRunsAndNoOther(t *testing.T) {
	forEachMinor(t, func(t *testing.T) {
		t.Helper()
		t.Setenv("VXTEST_CACHE", t.TempDir())
		t.Setenv("GOCACHE", t.TempDir())
		set, err := app.ToolchainVetSet(t.Context(), t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range goTestAnalyzers {
			t.Run(c.name, func(t *testing.T) {
				dir := coverRepo(t, copyFiles(c.files))
				freshVxtestCaches(t)
				wantCode, want := goTest(t, dir, "./...")
				if !slices.Contains(set.Default, c.name) {
					code, out, errOut := run(t, dir, "-all", "-build", "native", "-vet-engine", "vxlint", "-cache", t.TempDir(), "./...", "--", "-count=1")
					if wantCode != 0 || code != 0 || vetDiagnostics(out+errOut) != "" {
						t.Fatalf("this go test does not run %s: go test code %d, engine code %d\n%s%s", c.name, wantCode, code, want, out+errOut)
					}
					return
				}
				if wantCode == 0 || !strings.Contains(want, c.want) {
					t.Fatalf("go test must fail with %q, code %d:\n%s", c.want, wantCode, want)
				}
				code, out, errOut := run(t, dir, "-all", "-build", "native", "-vet-engine", "vxlint", "-cache", t.TempDir(), "./...", "--", "-count=1")
				if code != wantCode || vetDiagnostics(out+errOut) != vetDiagnostics(want) {
					t.Fatalf("code %d, want %d\nvxtest:\n%s\ngo test:\n%s", code, wantCode, out+errOut, want)
				}
			})
		}
		for _, c := range notRunByGoTest {
			t.Run(c.name+" stays silent", func(t *testing.T) {
				dir := coverRepo(t, copyFiles(c.files))
				freshVxtestCaches(t)
				if code, out := goTest(t, dir, "./..."); code != 0 {
					t.Fatalf("go test must pass, code %d:\n%s", code, out)
				}
				code, out, errOut := run(t, dir, "-all", "-build", "native", "-vet-engine", "vxlint", "-cache", t.TempDir(), "./...", "--", "-count=1")
				if code != 0 || vetDiagnostics(out+errOut) != "" {
					t.Fatalf("the engine must stay silent, code %d:\n%s", code, out+errOut)
				}
			})
		}
	})
}

type vetEvent struct{ Action, Package, ImportPath, Output string }

func vetEvents(raw string) []vetEvent {
	var out []vetEvent
	for l := range strings.SplitSeq(raw, "\n") {
		var e vetEvent
		if json.Unmarshal([]byte(l), &e) != nil {
			continue
		}
		switch e.Action {
		case "build-output", "build-fail", "fail":
			out = append(out, e)
		case "output":
			if strings.HasPrefix(e.Output, "# ") || strings.Contains(e.Output, ".go:") {
				out = append(out, e)
			}
		}
	}
	return out
}

func TestTheVxlintVetFailureHasTheTextAndJSONEventsOfGoTest(t *testing.T) {
	forEachMinor(t, func(t *testing.T) {
		t.Helper()
		files := goTestAnalyzers[6].files
		dir := coverRepo(t, copyFiles(files))
		t.Setenv("GOCACHE", t.TempDir())
		_, text := goTest(t, dir, "./...")
		_, js := goTest(t, dir, "-json", "./...")
		code, out, errOut := run(t, dir, "-all", "-build", "native", "-vet-engine", "vxlint", "-cache", t.TempDir(), "./...", "--", "-count=1")
		if code == 0 || vetDiagnostics(out+errOut) != vetDiagnostics(text) {
			t.Fatalf("text: code %d\nvxtest:\n%s\ngo test:\n%s", code, out+errOut, text)
		}
		_, jout, jerr := run(t, dir, "-all", "-build", "native", "-vet-engine", "vxlint", "-cache", t.TempDir(), "./...", "--", "-count=1", "-json")
		got, want := vetEvents(jout+jerr), vetEvents(js)
		if len(want) == 0 {
			t.Fatalf("go test -json has no vet event:\n%s", js)
		}
		if len(got) != len(want) {
			t.Fatalf("-json events %+v, go test %+v", got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("-json event %d: %+v, go test %+v", i, got[i], want[i])
			}
		}
	})
}

func goMinor(t *testing.T) string {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "go", "env", "GOVERSION").Output()
	if err != nil {
		t.Fatal(err)
	}
	v := strings.TrimPrefix(strings.TrimSpace(string(out)), "go")
	parts := strings.SplitN(v, ".", 3)
	if len(parts) < 2 {
		t.Fatalf("go version %q", v)
	}
	return "go" + parts[0] + "." + parts[1]
}

func TestGoTestVetFailureFormatMatchesTheRecordedOneOfItsMinor(t *testing.T) {
	forEachMinor(t, func(t *testing.T) {
		t.Helper()
		dir := coverRepo(t, copyFiles(goTestAnalyzers[6].files))
		t.Setenv("GOCACHE", t.TempDir())
		_, text := goTest(t, dir, "./...")
		_, js := goTest(t, dir, "-json", "./...")
		events, err := json.MarshalIndent(vetEvents(js), "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		for name, got := range map[string]string{"text.golden": vetDiagnostics(text) + "\n", "json.golden": string(events) + "\n"} {
			path := filepath.Join("testdata", "vetformat", goMinor(t), name)
			if os.Getenv("VXTEST_RECORD_VETFORMAT") != "" {
				if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(got), 0o600); err != nil {
					t.Fatal(err)
				}
				continue
			}
			want, err := os.ReadFile(filepath.Clean(path))
			if err != nil {
				t.Fatalf("no recorded format for %s (record with VXTEST_RECORD_VETFORMAT=1): %v", goMinor(t), err)
			}
			if string(want) != got {
				t.Errorf("%s: go test's vet failure changed\nrecorded:\n%s\nnow:\n%s", path, want, got)
			}
		}
	})
}

func TestVetSetOfEveryMinorIsDerivedFromItsToolchain(t *testing.T) {
	forEachMinor(t, func(t *testing.T) {
		t.Helper()
		t.Setenv("VXTEST_CACHE", t.TempDir())
		set, err := app.ToolchainVetSet(t.Context(), t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(set.Default, "printf") || !slices.Contains(set.Default, "bools") || slices.Contains(set.Default, "shadow") {
			t.Errorf("default analyzers %q", set.Default)
		}
		if !slices.Equal(set.GorootOff, []string{"-unsafeptr=false", "-unreachable=false"}) {
			t.Errorf("standard library flags %q", set.GorootOff)
		}
		for _, a := range set.Default {
			if !slices.Contains(set.All, a) {
				t.Errorf("go test runs %q, which go vet does not register", a)
			}
		}
	})
}
