package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	cases := []struct {
		name   string
		args   []string
		code   int
		stdout string
		stderr string
	}{
		{"no command prints usage", nil, 2, "", "Usage:"},
		{"an unknown command prints usage", []string{"build"}, 2, "", `unknown command "build"`},
		{"version prints the module version", []string{"version"}, 0, "vxc ", ""},
		{"help prints usage", []string{"help"}, 0, "vxc lint", ""},
		{"lint -h reaches vxlint", []string{"lint", "-h"}, 0, "", "usage: vxlint"},
		{"fix -h reaches vxc fix", []string{"fix", "-h"}, 0, "", "usage: vxc fix"},
		{"fmt -h reaches vxfmt", []string{"fmt", "-h"}, -1, "", "vxfmt"},
		{"debug without diff prints its usage", []string{"debug"}, 2, "", "vxc debug diff"},
		{"debug diff of a directory without a bundle fails", []string{"debug", "diff", "testdata-none", "testdata-none"}, 2, "", "vxc debug:"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			code := run(c.args, strings.NewReader(""), &out, &errOut)
			if c.code >= 0 && code != c.code {
				t.Fatalf("exit %d, want %d; stderr %q", code, c.code, errOut.String())
			}
			if !strings.Contains(out.String(), c.stdout) || !strings.Contains(errOut.String(), c.stderr) {
				t.Fatalf("stdout %q, stderr %q", out.String(), errOut.String())
			}
		})
	}
}

func TestLintRunsEveryFormatterVxfmtReproducesWithoutGolangciLint(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	dir := t.TempDir()
	files := map[string]string{
		"go.mod":        "module example.com/m\n\ngo 1.22\n",
		".golangci.yml": "version: \"2\"\nlinters:\n  default: none\nformatters:\n  enable: [gci, gofmt, gofumpt, goimports]\nissues:\n  max-same-issues: 0\n",
		"a.go":          "package m\n\nfunc f(a []int)  int { return len(a) }\n",
		"b.go":          "package m\n\nimport \"strings\"\nimport \"fmt\"\n\nvar _ = strings.ToLower\nvar _ = fmt.Sprint\n",
		"c.go":          "package m\n\nvar c = 1\n",
		"d.go":          "package m\n\nconst d = 0755\n",
		"e.go":          "package m\n\nimport (\n\t\"github.com/x/y\"\n\t\"fmt\"\n)\n\nvar _, _ = fmt.Sprint, y.Y\n",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var out, errOut bytes.Buffer
	code := run([]string{"lint", dir}, strings.NewReader(""), &out, &errOut)
	want := []string{"a.go:3:1: File is not properly formatted (gci)", "b.go:3:1: File is not properly formatted (gci)", "d.go:3:1: File is not properly formatted (gofumpt)", "e.go:4:1: File is not properly formatted (gci)"}
	for _, w := range want {
		if !strings.Contains(out.String(), w) {
			t.Fatalf("stdout %q lacks %q (stderr %q)", out.String(), w, errOut.String())
		}
	}
	if code != 1 || strings.Contains(out.String(), "c.go") || strings.Contains(errOut.String(), "golangci-lint is not installed") {
		t.Fatalf("code %d stdout %q stderr %q", code, out.String(), errOut.String())
	}
}

func gciModule(t *testing.T, settings string) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"go.mod":        "module example.com/m\n\ngo 1.22\n",
		".golangci.yml": "version: \"2\"\nlinters:\n  default: none\nformatters:\n  enable: [gci]\n  settings:\n    gci:\n" + settings,
		"pkg/a.go":      "package pkg\n\nimport (\n\t\"example.com/m/b\"\n\t\"fmt\"\n)\n\nvar _, _ = fmt.Sprint, b.B\n",
	}
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestLintRunsEveryGciSettingWithoutGolangciLint(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	dir := gciModule(t, "      sections: [localmodule, alias, dot, blank, prefix(github.com/x), default, standard]\n      custom-order: true\n      no-lex-order: true\n      no-inline-comments: true\n      no-prefix-comments: true\n      skip-generated: true\n")
	t.Chdir(filepath.Join(dir, "pkg"))
	var out, errOut bytes.Buffer
	code := run([]string{"lint", "."}, strings.NewReader(""), &out, &errOut)
	if code != 1 || !strings.Contains(out.String(), "a.go:4:1: File is not properly formatted (gci)") || strings.Contains(errOut.String(), "golangci-lint is not installed") {
		t.Fatalf("code %d stdout %q stderr %q", code, out.String(), errOut.String())
	}
}

func TestLintKeepsGciSectionsWithoutDefaultDelegated(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	dir := gciModule(t, "      sections: [standard, localmodule]\n      custom-order: true\n")
	var out, errOut bytes.Buffer
	code := run([]string{"lint", dir}, strings.NewReader(""), &out, &errOut)
	if code == 0 || !strings.Contains(errOut.String(), "golangci-lint is not installed") {
		t.Fatalf("code %d stdout %q stderr %q", code, out.String(), errOut.String())
	}
}

func TestWorkspaceUsesOnlyPublicModules(t *testing.T) {
	root := filepath.Join("..", "..")
	data, err := os.ReadFile(filepath.Join(root, "go.work"))
	if err != nil {
		t.Fatal(err)
	}
	var dirs []string
	inUse := false
	for line := range strings.Lines(string(data)) {
		s := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(s, "use ("):
			inUse = true
		case inUse && s == ")":
			inUse = false
		case inUse && s != "":
			dirs = append(dirs, s)
		case strings.HasPrefix(s, "use "):
			dirs = append(dirs, strings.TrimSpace(strings.TrimPrefix(s, "use ")))
		}
	}
	if len(dirs) == 0 {
		t.Fatal("go.work lists no modules")
	}
	for _, d := range dirs {
		clean := filepath.Clean(d)
		if clean == "bench" {
			t.Fatalf("go.work includes %s, which pulls in private modules", d)
		}
		mod, err := os.ReadFile(filepath.Join(root, clean, "go.mod"))
		if err != nil {
			t.Fatal(err)
		}
		text := string(mod)
		for _, forbidden := range []string{"github.com/versatile-sh/bench-engine", "github.com/versatile-sh/vxc/bench"} {
			if strings.Contains(text, forbidden) {
				t.Errorf("%s/go.mod requires private dependency %s", clean, forbidden)
			}
		}
	}
}

func TestLintRunsGofumptExtraRulesWithoutGolangciLint(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	dir := t.TempDir()
	files := map[string]string{
		"go.mod":        "module example.com/m\n\ngo 1.22\n",
		".golangci.yml": "version: \"2\"\nlinters:\n  default: none\nformatters:\n  enable: [gofumpt]\n  settings:\n    gofumpt:\n      extra-rules: true\n",
		"g.go":          "package m\n\nfunc g(a int, b int) {}\n",
		"c.go":          "package m\n\nfunc c() (n int) {\n\tn = 1\n\treturn\n}\n",
		"b.go":          "package m\n\nimport \"fmt\"\n\nfunc b() {\n\tfmt.Println(\n\t\t\"a\", \"b\")\n}\n",
		"n.go":          "package m\n\nfunc n(a, b int) (x, y string) { return x, y }\n",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var out, errOut bytes.Buffer
	code := run([]string{"lint", dir}, strings.NewReader(""), &out, &errOut)
	for _, w := range []string{"b.go:7:1: File is not properly formatted (gofumpt)", "c.go:5:1: File is not properly formatted (gofumpt)", "g.go:3:1: File is not properly formatted (gofumpt)"} {
		if !strings.Contains(out.String(), w) {
			t.Fatalf("stdout %q lacks %q (stderr %q)", out.String(), w, errOut.String())
		}
	}
	if code != 1 || strings.Contains(out.String(), "n.go") || strings.Contains(errOut.String(), "golangci-lint is not installed") {
		t.Fatalf("code %d stdout %q stderr %q", code, out.String(), errOut.String())
	}
}

func TestLintDelegatesMixedFormattersTogether(t *testing.T) {
	const cfg = "version: \"2\"\nlinters:\n  default: none\nformatters:\n  enable: [gofmt, gofumpt, swaggo]\n"
	for _, settings := range []string{"", "  settings:\n    gofumpt:\n      extra:\n        unknown-rule: true\n"} {
		dir := golangciDir(t, cfg+settings)
		if settings == "" {
			if err := os.Remove(filepath.Join(dir, "go.mod")); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte("package m\n\nfunc F()  {}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		var out, stderr bytes.Buffer
		code := run([]string{"lint", "-delegate=false", dir}, strings.NewReader(""), &out, &stderr)
		if code != 0 || !strings.Contains(stderr.String(), "not run: gofmt, gofumpt, swaggo") || strings.Contains(out.String(), "a.go:") {
			t.Fatalf("settings %q exit %d stdout %q stderr %q", settings, code, out.String(), stderr.String())
		}
	}
}
