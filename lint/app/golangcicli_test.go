package app_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/lint/app"
)

func cliModule(t *testing.T) string {
	t.Helper()
	dir := module(t)
	write(t, dir, map[string]string{
		"x.go":     "//go:build x\n\npackage m\n\nfunc TaggedX() {}\n",
		"c.go":     "//go:build c\n\npackage m\n\nfunc TaggedC() {}\n",
		"run/r.go": "// Package run is a fixture.\npackage run\n\nfunc InRun() {}\n",
		"pkg/p.go": "// Package pkg is a fixture.\npackage pkg\n\nfunc InPkg() {}\n",
	})
	return dir
}

type cliRun struct {
	code        int
	out, errOut string
}

func vxlint(t *testing.T, args ...string) cliRun {
	t.Helper()
	var out, errOut bytes.Buffer
	head := []string{"-no-cache", "-format", "text"}
	if len(args) > 0 && args[0] == "run" {
		head = append([]string{"run"}, head...)
		args = args[1:]
	}
	code := app.Tool{}.Main("vxlint", append(head, args...), &out, &errOut)
	return cliRun{code, out.String(), errOut.String()}
}

func TestGolangciCommandLinesRunAsTheNativeOnes(t *testing.T) {
	t.Chdir(cliModule(t))
	for _, c := range []struct{ golangci, native []string }{
		{[]string{"run", "./..."}, nil},
		{[]string{"run"}, nil},
		{[]string{"run", "."}, nil},
		{[]string{"-c", ".vxlint.yml", "."}, []string{"-config", ".vxlint.yml", "."}},
		{[]string{"run", "-c", ".vxlint.yml", "./..."}, []string{"-config", ".vxlint.yml"}},
		{[]string{"run", "--build-tags", "x", "./..."}, []string{"-tags", "x"}},
		{[]string{"run", "--build-tags=x,c"}, []string{"-tags", "x,c"}},
		{[]string{"run", "--build-tags", "x", "--build-tags", "c"}, []string{"-tags", "x,c"}},
		{[]string{"run", "-j", "4"}, []string{"-workers", "4"}},
		{[]string{"run", "--concurrency", "4", "./..."}, []string{"-workers", "4"}},
		{[]string{"run", "--concurrency=1"}, []string{"-workers", "1"}},
		{[]string{"run", "./...", "--timeout", "5m"}, []string{"-timeout", "5m"}},
		{[]string{"run", "--timeout=5m", "-c=.vxlint.yml", "./..."}, []string{"-timeout", "5m", "-config", ".vxlint.yml"}},
		{[]string{"run", "-v", "./..."}, nil},
		{[]string{"run", "run"}, []string{"./run"}},
		{[]string{"run", "./run/..."}, []string{"./run"}},
		{[]string{"run", "./...", "./run/...", "./pkg/..."}, nil},
		{[]string{"run", "./pkg/...", "pkg"}, []string{"pkg"}},
	} {
		t.Run(strings.Join(c.golangci, " "), func(t *testing.T) {
			got, want := vxlint(t, c.golangci...), vxlint(t, c.native...)
			if got != want {
				t.Fatalf("vxlint %q = %+v\nvxlint %q = %+v", c.golangci, got, c.native, want)
			}
			if got.code > 1 {
				t.Fatalf("vxlint %q exited %d: %s", c.golangci, got.code, got.errOut)
			}
		})
	}
}

func TestALeadingRunIsTheSubcommandNotTheDirectory(t *testing.T) {
	t.Chdir(cliModule(t))
	whole, dir := vxlint(t, "run"), vxlint(t, "./run")
	if !strings.Contains(whole.out, "m.go:") || strings.Contains(dir.out, "m.go:") || !strings.Contains(dir.out, "r.go:") {
		t.Fatalf("vxlint run = %+v\nvxlint ./run = %+v", whole, dir)
	}
}

func TestUnsupportedGolangciFlagsPrintOneLine(t *testing.T) {
	t.Chdir(cliModule(t))
	for _, c := range []struct {
		args []string
		flag string
	}{
		{[]string{"run", "--fix", "./..."}, "--fix"},
		{[]string{"run", "-E", "gosec"}, "-E"},
		{[]string{"run", "--enable=gosec,errcheck"}, "--enable"},
		{[]string{"run", "-D", "unused"}, "-D"},
		{[]string{"run", "--enable-only", "errcheck"}, "--enable-only"},
		{[]string{"run", "--default", "none"}, "--default"},
		{[]string{"run", "--out-format", "github-actions"}, "--out-format"},
		{[]string{"run", "--output.json.path", "stdout"}, "--output.json.path"},
		{[]string{"run", "--issues-exit-code", "0"}, "--issues-exit-code"},
		{[]string{"run", "./...", "--tests=false"}, "--tests"},
	} {
		got := vxlint(t, c.args...)
		want := "vxlint: flag " + c.flag + " of golangci-lint is not supported; see https://vxc.versatile.sh/docs/guide/linter/cli#coming-from-golangci-lint\n"
		if got.code != 2 || got.out != "" || got.errOut != want {
			t.Errorf("vxlint %q = %+v, want exit 2 and %q", c.args, got, want)
		}
	}
}

func TestUnknownFlagsStillPrintTheUsage(t *testing.T) {
	got := vxlint(t, "-nope")
	if got.code != 2 || !strings.Contains(got.errOut, "flag provided but not defined: -nope") || !strings.Contains(got.errOut, "usage: vxlint") {
		t.Fatalf("got %+v", got)
	}
}

func TestSeveralTreesAreLintedInOneRun(t *testing.T) {
	dir := t.TempDir()
	undocumented := "// Package p is a fixture.\npackage p\n\nfunc Missing() {}\n"
	write(t, dir, map[string]string{"go.mod": "module example.com/m\n\ngo 1.22\n", ".vxlint.yml": "rules: {}\n",
		"a/a.go": undocumented, "b/b.go": undocumented, "c/c.go": undocumented})
	t.Chdir(dir)
	for _, args := range [][]string{{"./a", "./b"}, {"./a/...", "./b/..."}, {"b", "a"}} {
		got := vxlint(t, append([]string{"-rules", "doc-comment"}, args...)...)
		if got.code != 1 || !strings.Contains(got.out, "a/a.go:4:6") || !strings.Contains(got.out, "b/b.go:4:6") || strings.Contains(got.out, "c/c.go") {
			t.Errorf("vxlint %q = %+v, want findings in a and b only, exit 1", args, got)
		}
	}
	nested := vxlint(t, "-rules", "doc-comment", "./a", "./a/...")
	if strings.Contains(nested.out, "b/b.go") || !strings.Contains(nested.out, "a/a.go:4:6") {
		t.Errorf("nested paths = %+v, want a only", nested)
	}
}
