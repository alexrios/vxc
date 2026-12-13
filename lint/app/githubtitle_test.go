package app_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/lint/app"
)

func TestGithubFormatNamesNolintFindingsAsGolangciLintDoes(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"go.mod":        "module example.com/n\n\ngo 1.22\n",
		"n.go":          "// Package n is a repro.\npackage n\n\n// X is short.\nvar X = 1 //nolint:lll // not long\n",
		".golangci.yml": "version: \"2\"\nlinters:\n  default: none\n  enable: [lll, nolintlint]\n",
	})
	t.Chdir(dir)
	var out, errOut bytes.Buffer
	err := app.Tool{}.Lint([]string{"-no-cache", "-format", "github", "./..."}, &out, &errOut)
	if failed(err) {
		t.Fatalf("%v: %s", err, errOut.String())
	}
	if !strings.Contains(out.String(), "title=nolintlint::") || strings.Contains(out.String(), "nolint-unused") {
		t.Fatalf("want title=nolintlint, got:\n%s", out.String())
	}
}
