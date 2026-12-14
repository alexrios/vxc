package app_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/vxc/lint/app"
	"github.com/versatile-sh/vxc/lint/app/typedhost"
	"github.com/versatile-sh/vxc/lint/typedapi"
)

type failingHost struct{ out typedapi.Outcome }

func (h failingHost) Run(context.Context, typedapi.Request) (typedapi.Outcome, error) {
	return h.out, nil
}

func (failingHost) Serve(string, time.Duration) error { return nil }

func TestAFailingAnalyzerExitsLikeGolangciLintsRunningError(t *testing.T) {
	for name, c := range map[string]struct {
		out  typedapi.Outcome
		want int
	}{
		"analyzer panic":  {typedapi.Outcome{Errors: []string{"p: boom: panic: x"}, AnalyzerErrors: []string{"p: boom: panic: x"}}, 3},
		"load failure":    {typedapi.Outcome{Errors: []string{"p: no export data"}}, 2},
		"both":            {typedapi.Outcome{Errors: []string{"p: boom: panic: x", "q: no export data"}, AnalyzerErrors: []string{"p: boom: panic: x"}}, 3},
		"no error at all": {typedapi.Outcome{}, 0},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			write(t, dir, map[string]string{"go.mod": "module example.com/f\n\ngo 1.22\n", "p/a.go": "package p\n"})
			t.Chdir(dir)
			var out, errOut strings.Builder
			code := app.Tool{Host: failingHost{c.out}}.Main("vxlint", []string{"-delegate=false", "-no-cache", "-typed", "govet", "."}, &out, &errOut)
			if code != c.want {
				t.Fatalf("exit %d, want %d\n%s", code, c.want, errOut.String())
			}
		})
	}
}

func TestAnAnalyzerPanicIsPrintedWhenTheWideTypecheckAlsoFails(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"go.mod": "module example.com/f\n\ngo 1.22\n", "p/a.go": "package p\n\nvar X int = \"s\"\n"})
	t.Chdir(dir)
	panicked := "example.com/f/p: wrapcheck: panic: boom\ngoroutine 7 [running]:"
	host := failingHost{typedapi.Outcome{Errors: []string{panicked}, AnalyzerErrors: []string{panicked}}}
	var out, errOut strings.Builder
	code := app.Tool{Host: host}.Main("vxlint", []string{"-delegate=false", "-no-cache", "-typed", "govet", "."}, &out, &errOut)
	if code != 3 || !strings.Contains(out.String(), `cannot use "s"`) {
		t.Fatalf("exit %d, want 3 with a typecheck report\nstdout:\n%s\nstderr:\n%s", code, out.String(), errOut.String())
	}
	if !strings.Contains(errOut.String(), "panic: boom") {
		t.Errorf("stderr drops the analyzer panic when the wide typecheck fails:\n%s", errOut.String())
	}
}

func TestReadThroughReportsTheAnalyzerPanicBeforeFindings(t *testing.T) {
	t.Chdir(fixture(t, map[string]string{
		"m.go":          "package m\n",
		".golangci.yml": "version: \"2\"\nlinters:\n  default: none\n  enable: [wrapcheck]\n",
	}))
	p := &typedapi.AnalyzerPanicError{Analyzer: "wrapcheck", Package: "m", Initial: true, Message: "boom", Stack: "trace"}
	host := failingHost{typedapi.Outcome{Panic: p, Errors: []string{p.Error()}, AnalyzerErrors: []string{p.Error()}}}
	var out, stderr strings.Builder
	code := app.Tool{Host: host}.Main("vxlint", []string{"-no-cache", "."}, &out, &stderr)
	const detail = `wrapcheck: package \"m\" (isInitialPkg: true, needAnalyzeSource: true): boom`
	const want = `level=error msg="[runner] Panic: ` + detail + `: trace"
level=warning msg="[runner] Can't run linter goanalysis_metalinter: goanalysis_metalinter: ` + detail + `"
level=error msg="Running error: can't run linter goanalysis_metalinter\ngoanalysis_metalinter: ` + detail + `"
`
	if code != 3 || out.Len() != 0 || stderr.String() != want {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out.String(), stderr.String())
	}
}

func TestReviveSetupErrorLeavesOtherLintersRunning(t *testing.T) {
	for _, tc := range []struct {
		enable string
		code   int
		want   string
	}{
		{"revive", 7, "0 issues.\n"},
		{"revive, gochecknoinits", 1, "(gochecknoinits)"},
	} {
		t.Run(tc.enable, func(t *testing.T) {
			t.Chdir(fixture(t, map[string]string{
				"init.go":       "package m\nfunc init() {}\n",
				".golangci.yml": "version: \"2\"\nlinters:\n  default: none\n  enable: [" + tc.enable + "]\n  settings:\n    revive:\n      rules: [{name: package-comments}, {}]\n",
			}))
			var out, stderr strings.Builder
			code := app.Tool{Host: typedhost.Host{}}.Main("vxlint", []string{"-no-cache", "."}, &out, &stderr)
			if code != tc.code || !strings.Contains(out.String(), tc.want) || strings.Contains(out.String(), "(revive)") ||
				stderr.String() != `level=error msg="[linters_context] setup revive: cannot find rule: "`+"\n" {
				t.Fatalf("exit %d, stdout %q, stderr %q", code, out.String(), stderr.String())
			}
		})
	}
}
