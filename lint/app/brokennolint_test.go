package app_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/lint/app"
)

func TestAPackageThatFailsToLoadReportsNoUnusedNolint(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"go.mod":        "module example.com/n\n\ngo 1.22\n\nrequire example.com/missing v1.0.0\n",
		"n.go":          "// Package n is a repro.\npackage n\n\nimport _ \"example.com/missing\"\n\n// X is global.\nvar X = 1 //nolint:gochecknoglobals // kept\n",
		".golangci.yml": "version: \"2\"\nlinters:\n  default: none\n  enable: [gochecknoglobals, nolintlint]\n",
	})
	t.Setenv("GOFLAGS", "-mod=mod")
	t.Setenv("GOPROXY", "off")
	t.Setenv("GOMODCACHE", t.TempDir())
	t.Chdir(dir)
	var out, errOut bytes.Buffer
	err := app.Tool{}.Lint([]string{"-no-cache", "./..."}, &out, &errOut)
	if !failed(err) && !found(err) {
		t.Fatalf("want a failing run, got %v", err)
	}
	if strings.Contains(out.String(), "is unused for linter") {
		t.Fatalf("unused-directive finding for a package that did not load:\n%s%s", out.String(), errOut.String())
	}
}
