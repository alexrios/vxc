package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReproducedFormattersRunWithoutDelegation(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"go.mod":        "module example.com/m\n\ngo 1.24\n",
		"a.go":          "package m\n\nimport (\n\t\"os\"\n\t\"fmt\"\n)\n\nfunc F() { fmt.Println(os.Args) }\n",
		".golangci.yml": "version: \"2\"\nlinters:\n  default: none\nformatters:\n  enable: [gofmt, goimports]\n",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var out, errOut bytes.Buffer
	code := tool().Main("vxlint", []string{"-delegate=false", dir}, &out, &errOut)
	if strings.Contains(errOut.String(), "not run") {
		t.Fatalf("formatters vxfmt reproduces were delegated: %s", errOut.String())
	}
	if code != 1 || !strings.Contains(out.String(), "(gofmt)") {
		t.Fatalf("exit %d, want 1 with the gofmt finding; stdout %q stderr %q", code, out.String(), errOut.String())
	}
}

func TestUnsupportedFormatterKeepsTheWholeSetDelegated(t *testing.T) {
	for _, tc := range []struct {
		name, settings string
		module         bool
	}{
		{"unsupported option", "  settings:\n    gofumpt:\n      extra:\n        unknown-rule: true\n", true},
		{"missing module", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			files := map[string]string{
				"a.go":          "package m\n\nfunc F()  {}\n",
				".golangci.yml": "version: \"2\"\nlinters:\n  default: none\nformatters:\n  enable: [gofmt, gofumpt, swaggo]\n" + tc.settings,
			}
			if tc.module {
				files["go.mod"] = "module example.com/m\n\ngo 1.24\n"
			}
			for name, body := range files {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			var out, stderr bytes.Buffer
			code := tool().Main("vxlint", []string{"-delegate=false", dir}, &out, &stderr)
			if code != 0 || !strings.Contains(stderr.String(), "not run: gofmt, gofumpt, swaggo") || strings.Contains(out.String(), "a.go:") {
				t.Fatalf("exit %d stdout %q stderr %q", code, out.String(), stderr.String())
			}
		})
	}
}
