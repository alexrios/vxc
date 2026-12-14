package main

import (
	"os/exec"
	"strings"
	"testing"

	lintcoverage "github.com/versatile-sh/vxc/lint/coverage"
)

func TestCommandsExcludeHostedAnalyzers(t *testing.T) {
	inv, err := lintcoverage.Load()
	if err != nil {
		t.Fatal(err)
	}
	linters := map[string]bool{}
	for _, l := range inv.Linters {
		if l.Kind == "linter" && l.Module != "" {
			linters[l.Module] = true
		}
	}
	delete(linters, "golang.org/x/tools")
	cmd := exec.Command("go", "list", "-buildvcs=false", "-deps", "-f", "{{if .Module}}{{.Module.Path}} {{.ImportPath}}{{end}}", ".", "./vxc-typed", "github.com/versatile-sh/vxc/lint/cmd/vxlint", "github.com/versatile-sh/vxc/lint/cmd/vxlint-typed")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, out)
	}
	for line := range strings.SplitSeq(strings.TrimSpace(string(out)), "\n") {
		module, pkg, ok := strings.Cut(line, " ")
		if !ok {
			t.Fatalf("unexpected go list output %q", line)
		}
		const passes = "golang.org/x/tools/go/analysis/passes/"
		const staticcheck = "github.com/versatile-sh/vxc/tools/staticcheck/"
		switch pkg {
		case "github.com/go-critic/go-critic/linter", passes + "inspect", passes + "ctrlflow", passes + "buildssa", staticcheck + "staticcheck/fakereflect", staticcheck + "staticcheck/fakejson", staticcheck + "staticcheck/fakexml":
			continue
		}
		if strings.HasPrefix(pkg, "github.com/versatile-sh/vxc/lint/host") || linters[module] || strings.HasPrefix(pkg, passes) ||
			strings.HasPrefix(pkg, staticcheck+"staticcheck/") || strings.HasPrefix(pkg, staticcheck+"simple/") ||
			strings.HasPrefix(pkg, staticcheck+"quickfix/") || strings.HasPrefix(pkg, staticcheck+"stylecheck/") {
			t.Errorf("shipped command depends on %s", pkg)
		}
	}
}
