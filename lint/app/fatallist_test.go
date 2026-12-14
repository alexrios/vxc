package app_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/lint/app"
	"github.com/versatile-sh/vxc/lint/app/typedhost"
)

func TestAnUnloadableModulePrintsTheGoListError(t *testing.T) {
	root, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		t.Fatal(err)
	}
	real := filepath.Join(strings.TrimSpace(string(root)), "bin", "go")
	bin := t.TempDir()
	script := "#!/bin/sh\nfor arg in \"$@\"; do\n\tif [ \"$arg\" = \"-compiled\" ]; then\n\t\techo 'fatal error: unloadable module' >&2\n\t\texit 1\n\tfi\ndone\nexec " + real + " \"$@\"\n"
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"go.mod":       "module example.com/m\n\ngo 1.22\n\nrequire example.com/dep v0.0.0\n\nreplace example.com/dep => ./dep\n",
		"app/a.go":     "package app\n\nimport \"example.com/dep/cg\"\n\nfunc f() int { return int(cg.Level) }\n",
		"dep/go.mod":   "module example.com/dep\n\ngo 1.22\n",
		"dep/cg/cg.go": "package cg\n\n/*\n#include <stdint.h>\n*/\nimport \"C\"\n\nconst Level = C.int(1)\n",
	})
	t.Chdir(dir)
	var out, errOut strings.Builder
	code := app.Tool{Host: typedhost.Host{}}.Main("vxlint", []string{"-delegate=false", "-no-cache", "-no-config", "-rules", "none", "-typed", "ineffassign", "./..."}, &out, &errOut)
	want := "level=error msg=\"Running error: context loading failed: no go files to analyze: running `go mod tidy` may solve the problem\"\n"
	if code != 5 || out.String() != "" || errOut.String() != want {
		t.Fatalf("exit %d, want 5 and %q on standard error\n%s\n%s", code, want, out.String(), errOut.String())
	}
}
