package build_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/test/build"
)

type fixture struct {
	name, goVersion                    string
	files                              map[string]string
	goFiles, testGoFiles, xtestGoFiles []string
}

var fixtures = []fixture{
	{
		name:      "tests-examples-xtest",
		goVersion: "1.27",
		files: map[string]string{
			"p/p.go":      "package p\n\nfunc Add(a, b int) int { return a + b }\n",
			"p/p_test.go": "package p\n\nimport (\n\t\"fmt\"\n\t\"testing\"\n)\n\nfunc TestAdd(t *testing.T) {\n\tt.Log(\"adding\")\n\tif Add(1, 2) != 3 {\n\t\tt.Fatal(\"add\")\n\t}\n}\n\nfunc TestFail(t *testing.T) { t.Error(\"boom\") }\n\nfunc TestSub(t *testing.T) {\n\tt.Run(\"a\", func(t *testing.T) { t.Log(\"sub\") })\n}\n\nfunc BenchmarkAdd(b *testing.B) {\n\tfor range b.N {\n\t\tAdd(1, 2)\n\t}\n}\n\nfunc FuzzAdd(f *testing.F) {\n\tf.Add(1)\n\tf.Fuzz(func(t *testing.T, n int) { _ = Add(n, n) })\n}\n\nfunc ExampleAdd() {\n\tfmt.Println(Add(2, 2))\n\t// Output: 4\n}\n\nfunc ExampleAdd_unordered() {\n\tfmt.Println(1)\n\tfmt.Println(2)\n\t// Unordered output:\n\t// 2\n\t// 1\n}\n\nfunc ExampleAdd_noOutput() {\n\tfmt.Println(\"never run\")\n}\n",
			"p/x_test.go": "package p_test\n\nimport (\n\t\"testing\"\n\n\t\"example.com/m/p\"\n)\n\nfunc TestExternal(t *testing.T) {\n\tif p.Add(2, 3) != 5 {\n\t\tt.Fatal(\"external\")\n\t}\n}\n",
		},
		goFiles:      []string{"p.go"},
		testGoFiles:  []string{"p_test.go"},
		xtestGoFiles: []string{"x_test.go"},
	},
	{
		name:      "testing-reports-a-test-binary",
		goVersion: "1.27",
		files: map[string]string{
			"p/p.go":      "package p\n\nimport \"testing\"\n\nfunc InTest() bool { return testing.Testing() }\n",
			"p/p_test.go": "package p\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {\n\tif !InTest() {\n\t\tt.Fatal(\"testing.Testing() is false\")\n\t}\n}\n",
		},
		goFiles:     []string{"p.go"},
		testGoFiles: []string{"p_test.go"},
	},
	{
		name:      "frames-of-the-test-main",
		goVersion: "1.27",
		files: map[string]string{
			"p/p.go":      "package p\n",
			"p/p_test.go": "package p\n\nimport (\n\t\"fmt\"\n\t\"os\"\n\t\"runtime\"\n\t\"testing\"\n)\n\nfunc TestMain(m *testing.M) {\n\tpcs := make([]uintptr, 16)\n\tfr := runtime.CallersFrames(pcs[:runtime.Callers(0, pcs)])\n\tfor {\n\t\tf, more := fr.Next()\n\t\tfmt.Printf(\"frame %s %s:%d\\n\", f.Function, f.File, f.Line)\n\t\tif !more {\n\t\t\tbreak\n\t\t}\n\t}\n\tos.Exit(m.Run())\n}\n\nfunc TestA(t *testing.T) {}\n",
		},
		goFiles:     []string{"p.go"},
		testGoFiles: []string{"p_test.go"},
	},
	{
		name:      "testmain",
		goVersion: "1.27",
		files: map[string]string{
			"p/p.go":      "package p\n",
			"p/p_test.go": "package p\n\nimport (\n\t\"fmt\"\n\t\"os\"\n\t\"testing\"\n)\n\nfunc TestMain(m *testing.M) {\n\tfmt.Println(\"setup\")\n\tcode := m.Run()\n\tfmt.Println(\"teardown\")\n\tos.Exit(code)\n}\n\nfunc TestA(t *testing.T) {}\n",
		},
		goFiles:     []string{"p.go"},
		testGoFiles: []string{"p_test.go"},
	},
	{
		name:      "go1.21-loop-variables",
		goVersion: "1.21",
		files: map[string]string{
			"p/p.go":      "package p\n\nfunc Captured() []int {\n\tvar fs []func() int\n\tfor i := 0; i < 3; i++ {\n\t\tfs = append(fs, func() int { return i })\n\t}\n\tvar out []int\n\tfor _, f := range fs {\n\t\tout = append(out, f())\n\t}\n\treturn out\n}\n",
			"p/p_test.go": "package p\n\nimport \"testing\"\n\nfunc TestCaptured(t *testing.T) { t.Log(Captured()) }\n",
		},
		goFiles:     []string{"p.go"},
		testGoFiles: []string{"p_test.go"},
	},
	{
		name:      "only-external-tests",
		goVersion: "1.27",
		files: map[string]string{
			"p/p.go":      "package p\n\nconst V = 7\n",
			"p/x_test.go": "package p_test\n\nimport (\n\t\"testing\"\n\n\t\"example.com/m/p\"\n)\n\nfunc TestV(t *testing.T) { t.Log(p.V) }\n",
		},
		goFiles:      []string{"p.go"},
		xtestGoFiles: []string{"x_test.go"},
	},
	{
		name:      "a-dependency-of-the-external-test-imports-the-package",
		goVersion: "1.27",
		files: map[string]string{
			"p/p.go":      "package p\n\nfunc F() int { return 1 }\n",
			"q/q.go":      "package q\n\nimport \"example.com/m/p\"\n\nfunc G() int { return p.F() + 1 }\n",
			"p/x_test.go": "package p_test\n\nimport (\n\t\"testing\"\n\n\t\"example.com/m/p\"\n\t\"example.com/m/q\"\n)\n\nfunc TestG(t *testing.T) {\n\tif q.G() != p.F()+1 {\n\t\tt.Fatal(\"G\")\n\t}\n}\n",
		},
		goFiles:      []string{"p.go"},
		xtestGoFiles: []string{"x_test.go"},
	},
}

var durations = regexp.MustCompile(`\([0-9.]+s\)|\t[0-9.]+s\n`)

func env(t *testing.T) []string {
	t.Helper()
	t.Setenv("GOWORK", "off")
	t.Setenv("GOFLAGS", "")
	return os.Environ()
}

func setup(t *testing.T, f fixture) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{"go.mod": "module example.com/m\n\ngo " + f.goVersion + "\n"}
	for k, v := range f.files {
		files[k] = v
	}
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func runBinary(t *testing.T, bin, dir string, args ...string) (int, string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), bin, args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	var exit *exec.ExitError
	switch {
	case errors.As(err, &exit):
		return exit.ExitCode(), string(out)
	case err != nil:
		t.Fatal(err)
	}
	return 0, string(out)
}

func goTestBinary(t *testing.T, pdir string) string {
	t.Helper()
	ref := filepath.Join(t.TempDir(), "ref.test")
	cmd := exec.CommandContext(t.Context(), "go", "test", "-c", "-o", ref, ".")
	cmd.Dir = pdir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go test -c: %v\n%s", err, out)
	}
	return ref
}

func sameBehaviour(t *testing.T, ref, bin, pdir string) {
	t.Helper()
	for _, args := range [][]string{
		{"-test.v=true"},
		{},
		{"-test.list=."},
		{"-test.v=test2json", "-test.run=Add|Sub|A$"},
	} {
		wantCode, want := runBinary(t, ref, pdir, args...)
		gotCode, got := runBinary(t, bin, pdir, args...)
		want, got = durations.ReplaceAllString(want, "D"), durations.ReplaceAllString(got, "D")
		if wantCode != gotCode || want != got {
			t.Errorf("%v: exit go test -c %d, built %d\ngo test -c:\n%s\nbuilt:\n%s", args, wantCode, gotCode, want, got)
		}
	}
}

func fixturePackage(f fixture, dir string) build.Package {
	return build.Package{ImportPath: "example.com/m/p", Dir: filepath.Join(dir, "p"), ModulePath: "example.com/m", GoVersion: f.goVersion, GoFiles: f.goFiles, TestGoFiles: f.testGoFiles, XTestGoFiles: f.xtestGoFiles}
}

func TestANativeTestBinaryBehavesLikeTheOneGoTestBuilds(t *testing.T) {
	for _, f := range fixtures {
		t.Run(f.name, func(t *testing.T) {
			environ := env(t)
			dir := setup(t, f)
			ref := goTestBinary(t, filepath.Join(dir, "p"))
			bin := filepath.Join(t.TempDir(), "native.test")
			req := build.Request{Package: fixturePackage(f, dir), Binary: bin, Work: t.TempDir(), Env: environ}
			if err := build.Build(t.Context(), req); err != nil {
				t.Fatal(err)
			}
			sameBehaviour(t, ref, bin, filepath.Join(dir, "p"))
		})
	}
}

func TestWhatTheSkeletonCannotBuildIsUnsupported(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		pkg   build.Package
	}{
		{"embed pattern without matches", map[string]string{"p/p.go": "package p\n\nimport _ \"embed\"\n\n//go:embed missing.txt\nvar s string\n"}, build.Package{GoFiles: []string{"p.go"}}},
		{"embed file with a reserved name", map[string]string{"p/p.go": "package p\n\nimport _ \"embed\"\n\n//go:embed aux.txt\nvar s string\n", "p/aux.txt": "a\n"}, build.Package{GoFiles: []string{"p.go"}}},
		{"embed pattern into another module", map[string]string{"p/p.go": "package p\n\nimport _ \"embed\"\n\n//go:embed sub\nvar s string\n", "p/sub/go.mod": "module sub\n", "p/sub/a.txt": "a\n"}, build.Package{GoFiles: []string{"p.go"}}},
		{"import C outside the cgo files", map[string]string{"p/p.go": "package p\n\nimport \"C\"\n"}, build.Package{GoFiles: []string{"p.go"}}},
		{"cgo with C++", map[string]string{"p/p.go": "package p\n\nimport \"C\"\n", "p/x.cc": "int x() { return 1; }\n"}, build.Package{CgoFiles: []string{"p.go"}}},
		{"cgo with pkg-config", map[string]string{"p/p.go": "package p\n\n// #cgo pkg-config: zlib\nimport \"C\"\n"}, build.Package{CgoFiles: []string{"p.go"}}},
		{"cgo flag outside the allow-list", map[string]string{"p/p.go": "package p\n\n// #cgo CFLAGS: -fplugin=x.so\nimport \"C\"\n"}, build.Package{CgoFiles: []string{"p.go"}}},
		{"cgo -fno flag go does not allow", map[string]string{"p/p.go": "package p\n\n// #cgo CFLAGS: -fno-builtin\nimport \"C\"\n"}, build.Package{CgoFiles: []string{"p.go"}}},
		{"cgo -lto_library", map[string]string{"p/p.go": "package p\n\n// #cgo LDFLAGS: -lto_library x\nimport \"C\"\n"}, build.Package{CgoFiles: []string{"p.go"}}},
		{"cgo -l with a dash", map[string]string{"p/p.go": "package p\n\n// #cgo LDFLAGS: -l-foo\nimport \"C\"\n"}, build.Package{CgoFiles: []string{"p.go"}}},
		{"cgo -march with a dash", map[string]string{"p/p.go": "package p\n\n// #cgo CFLAGS: -march=-x\nimport \"C\"\n"}, build.Package{CgoFiles: []string{"p.go"}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			environ := env(t)
			dir := setup(t, fixture{goVersion: "1.27", files: tc.files})
			pkg := tc.pkg
			pkg.ImportPath, pkg.Dir, pkg.ModulePath, pkg.GoVersion = "example.com/m/p", filepath.Join(dir, "p"), "example.com/m", "1.27"
			err := build.Build(t.Context(), build.Request{Package: pkg, Binary: filepath.Join(t.TempDir(), "p.test"), Work: t.TempDir(), Env: environ})
			if !errors.Is(err, build.ErrUnsupported) {
				t.Fatalf("got %v, want ErrUnsupported", err)
			}
		})
	}
}

func TestACompileErrorNamesThePackage(t *testing.T) {
	environ := env(t)
	dir := setup(t, fixture{goVersion: "1.27", files: map[string]string{"p/p.go": "package p\n", "p/p_test.go": "package p\n\nimport \"testing\"\n\nfunc TestB(t *testing.T) { var x int = \"s\"; _ = x }\n"}})
	pkg := build.Package{ImportPath: "example.com/m/p", Dir: filepath.Join(dir, "p"), ModulePath: "example.com/m", GoVersion: "1.27", GoFiles: []string{"p.go"}, TestGoFiles: []string{"p_test.go"}}
	err := build.Build(t.Context(), build.Request{Package: pkg, Binary: filepath.Join(t.TempDir(), "p.test"), Work: t.TempDir(), Env: environ})
	var ce *build.CompileError
	if !errors.As(err, &ce) || ce.Package != "example.com/m/p" || !strings.Contains(ce.Output, "cannot use \"s\"") {
		t.Fatalf("got %v", err)
	}
}
