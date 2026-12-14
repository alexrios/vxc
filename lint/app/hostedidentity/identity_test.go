// Package app_test also holds the output-identity guard for hosted linters;
// CONTRIBUTING.md explains how to add a case.
package hostedidentity_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/lint/app"
	"github.com/versatile-sh/vxc/lint/app/internal/hostedcase"
	"github.com/versatile-sh/vxc/lint/app/typedhost"
	"github.com/versatile-sh/vxc/lint/typed"
)

var knownDivergences = map[string]string{}

func TestHostedIdentity(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("..", "testdata", "identity", "*.txtar"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no identity cases: %v", err)
	}
	for _, p := range paths {
		name := strings.TrimSuffix(filepath.Base(p), ".txtar")
		linter, _, _ := strings.Cut(name, ".")
		t.Run(name, func(t *testing.T) {
			if testing.Short() {
				t.Skip("runs the typed host on a module per linter")
			}
			if issue, ok := knownDivergences[linter]; ok {
				t.Logf("known divergence, tracked in %s", issue)
			}
			src, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			files, expected, exit := hostedcase.SplitCase(string(src))
			settings := files["settings"]
			delete(files, "settings")
			dir := t.TempDir()
			for name, body := range files {
				full := filepath.Join(dir, name)
				if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			cfg := "version: \"2\"\nlinters:\n  default: none\n  enable: [" + linter + "]\n"
			if settings != "" {
				cfg += "  settings:\n    " + linter + ":\n" + settings
			}
			cfg += "  exclusions:\n    generated: disable\nissues:\n  max-issues-per-linter: 0\n  max-same-issues: 0\n  uniq-by-line: false\n"
			if err := os.WriteFile(filepath.Join(dir, ".golangci.yml"), []byte(cfg), 0o600); err != nil {
				t.Fatal(err)
			}
			var out, errOut bytes.Buffer
			t.Chdir(dir)
			wantExit := "0"
			if expected != "" {
				wantExit = "1"
			}
			if exit != "" {
				wantExit = exit
			}
			code := app.Tool{Host: typedhost.Host{}}.Main("vxlint", []string{"-format", "text", "-delegate=false", "-no-cache", "."}, &out, &errOut)
			if strconv.Itoa(code) != wantExit {
				t.Fatalf("vxlint exit %d, golangci-lint %s:\n%s", code, wantExit, errOut.String())
			}
			got := hostedcase.Normalise(out.String(), linter)
			if got == expected {
				return
			}
			if issue, ok := knownDivergences[linter]; ok {
				t.Logf("still diverges (%s):\n%s", issue, hostedcase.DiffLines(expected, got))
				return
			}
			t.Fatalf("%s differs from golangci-lint (-golangci-lint +vxlint):\n%s", linter, hostedcase.DiffLines(expected, got))
		})
	}
}

func TestEveryPortedLinterHasAnIdentityCase(t *testing.T) {
	linters := map[string]bool{}
	for _, name := range typed.Ported() {
		linters[typed.Registry[name].Linter] = true
	}
	if len(linters) == 0 {
		t.Fatal("no ported linter in the typed registry")
	}
	for name := range linters {
		if _, err := os.Stat(filepath.Join("..", "testdata", "identity", name+".txtar")); err != nil {
			t.Errorf("ported linter %s has no testdata/identity/%s.txtar: %v", name, name, err)
		}
	}
}
