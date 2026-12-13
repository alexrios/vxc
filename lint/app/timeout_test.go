package app_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/lint/app"
)

func TestATimeoutExitsLikeGolangciLintWithNothingOnStdout(t *testing.T) {
	dir := t.TempDir()
	body := "version: \"2\"\nrun:\n  timeout: 1ns\nlinters:\n  default: none\n  enable: [gochecknoinits]\n"
	write(t, dir, map[string]string{"go.mod": "module example.com/m\n\ngo 1.24\n", "a.go": "package m\n\nfunc init() {}\n", ".golangci.yml": body})
	for name, args := range map[string][]string{"config": {dir}, "flag": {"-timeout", "1ns", "-no-config", "-rules", "no-init", dir}} {
		var out, errOut bytes.Buffer
		tool := app.Tool{}
		got := tool.Main("vxlint", args, &out, &errOut)
		if got != 4 || out.Len() != 0 || !strings.Contains(errOut.String(), "Timeout exceeded: try increasing it by passing --timeout option") {
			t.Errorf("%s: status %d, out %q, err %q; want 4, nothing, the golangci-lint message", name, got, out.String(), errOut.String())
		}
	}
}

func TestATimeoutOfZeroOrAFlagThatBeatsTheConfigRunsNormally(t *testing.T) {
	dir := t.TempDir()
	body := "version: \"2\"\nrun:\n  timeout: 1ns\nlinters:\n  default: none\n  enable: [gochecknoinits]\n"
	write(t, dir, map[string]string{"go.mod": "module example.com/m\n\ngo 1.24\n", "a.go": "package m\n\nfunc init() {}\n", ".golangci.yml": body})
	var out bytes.Buffer
	err := app.Lint([]string{"-timeout", "0", dir}, &out, &bytes.Buffer{})
	if !errors.Is(err, app.ErrFindings) || !strings.Contains(out.String(), "a.go:3") {
		t.Fatalf("err = %v, out = %q, want the finding", err, out.String())
	}
}

func TestConfigNotesPrintOnceWithARunTimeoutAndMessageFiltersApply(t *testing.T) {
	dir := t.TempDir()
	body := "version: \"2\"\nrun:\n  timeout: 5m\nlinters:\n  default: none\n  enable: [gochecknoinits]\nissues:\n  exclude: [\"INIT\"]\nformatters:\n  exclusions:\n    generated: lax\n"
	write(t, dir, map[string]string{"go.mod": "module example.com/m\n\ngo 1.24\n", "a.go": "package m\n\nfunc init() {}\n", ".golangci.yml": body})
	var out, errOut bytes.Buffer
	got := app.Tool{}.Main("vxlint", []string{"-delegate=false", dir}, &out, &errOut)
	if got != 0 || strings.Contains(out.String(), "a.go") {
		t.Errorf("status %d, out %q; issues.exclude must hide the init finding", got, out.String())
	}
	for _, note := range []string{"formatters.exclusions.generated is not applied", "run.timeout is not applied", "issues.exclude is not applied"} {
		if n := strings.Count(errOut.String(), note); note != "formatters.exclusions.generated is not applied" && n != 0 || n > 1 {
			t.Errorf("note %q printed %d times in %q", note, n, errOut.String())
		}
	}
}
