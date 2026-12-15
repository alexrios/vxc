package app_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/lint/app"
	"github.com/versatile-sh/vxc/lint/coverage"
	"github.com/versatile-sh/vxc/lint/typed"
)

type claim struct {
	doc, text string
	check     func(t *testing.T)
}

func spaces(s string) string {
	return strings.TrimSpace(regexp.MustCompile(`\s+`).ReplaceAllString(s, " "))
}

func TestDocClaims(t *testing.T) {
	for _, c := range claims() {
		t.Run(c.text, func(t *testing.T) {
			doc, err := os.ReadFile(filepath.Join("..", "..", c.doc))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(spaces(string(doc)), spaces(c.text)) {
				t.Fatalf("%s no longer says %q: update the claim and its check together", c.doc, c.text)
			}
			c.check(t)
		})
	}
}

func lintIn(dir string, args ...string) (string, string, error) {
	var out, errOut bytes.Buffer
	err := app.Lint(append(append([]string{"-format", "text"}, args...), dir), &out, &errOut)
	return out.String(), errOut.String(), err
}

func found(err error) bool { return errors.Is(err, app.ErrFindings) }

func failed(err error) bool { return err != nil && !found(err) }

const brokenFile = "package m\n\nfunc {\n"

func claims() []claim {
	const doc = "docs/configuration.md"
	return []claim{
		{doc, "`-config path` uses that file and skips the search. `-no-config` ignores any file and runs golangci-lint's default set, as `golangci-lint run --no-config` does. Giving both is an error.", func(t *testing.T) {
			t.Helper()
			dir := module(t)
			write(t, dir, map[string]string{".vxlint.yml": "rules: {doc-comment: off}\n", "on.yml": "rules: {doc-comment: error}\n"})
			if _, _, err := lintIn(dir); err != nil {
				t.Fatalf("the found file: %v", err)
			}
			write(t, dir, map[string]string{".vxlint.yml": "rules:\n  nope: off\n"})
			if _, _, err := lintIn(dir); !failed(err) {
				t.Fatalf("a bad file: %v", err)
			}
			if _, _, err := lintIn(dir, "-no-config", "-rules", "none"); err != nil {
				t.Fatalf("-no-config: %v", err)
			}
			write(t, dir, map[string]string{".vxlint.yml": "rules: {doc-comment: off}\n"})
			if _, _, err := lintIn(dir, "-config", filepath.Join(dir, "on.yml")); !found(err) {
				t.Fatalf("-config: %v", err)
			}
			if _, _, err := lintIn(dir, "-config", filepath.Join(dir, "on.yml"), "-no-config"); !failed(err) {
				t.Fatalf("both: %v", err)
			}
		}},
		{doc, "`-rules a,b` runs exactly the named rules, even when the file turns one off at the top level", func(t *testing.T) {
			t.Helper()
			dir := module(t)
			write(t, dir, map[string]string{".vxlint.yml": "rules: {doc-comment: off}\n"})
			out, _, err := lintIn(dir, "-rules", "doc-comment")
			if !found(err) || !strings.Contains(out, "m.go:7:6") {
				t.Fatalf("got %q %v", out, err)
			}
		}},
		{doc, "| 0 | No finding of severity `error` (warnings may exist); with a golangci-lint config read directly, no finding |", func(t *testing.T) {
			t.Helper()
			dir := module(t)
			write(t, dir, map[string]string{".vxlint.yml": "rules: {doc-comment: warn}\n"})
			out, _, err := lintIn(dir)
			if err != nil || !strings.Contains(out, "m.go:7:6") {
				t.Fatalf("got %q %v", out, err)
			}
			golangci := t.TempDir()
			write(t, golangci, map[string]string{"go.mod": "module example.com/m\n\ngo 1.24\n", "a.go": "package m\n\nfunc init() {}\n",
				".golangci.yml": "version: \"2\"\nlinters:\n  default: none\n  enable: [gochecknoinits]\nseverity:\n  default: warning\n"})
			if out, _, err := lintIn(golangci); !found(err) || !strings.Contains(out, "a.go:3:1") {
				t.Fatalf("a warning under a golangci-lint config: got %q %v, want exit 1", out, err)
			}
		}},
		{doc, "| 1 | At least one finding of severity `error`, or more warnings than `-max-warnings N` (when N is 0 or more), and no failure |", func(t *testing.T) {
			t.Helper()
			dir := module(t)
			write(t, dir, map[string]string{".vxlint.yml": "rules: {doc-comment: warn}\n"})
			if _, _, err := lintIn(dir, "-max-warnings", "1"); err != nil {
				t.Fatalf("one warning under 1: %v", err)
			}
			if _, _, err := lintIn(dir, "-max-warnings", "0"); !found(err) {
				t.Fatalf("one warning over 0: %v", err)
			}
			write(t, dir, map[string]string{".vxlint.yml": "rules: {doc-comment: error}\n"})
			if _, _, err := lintIn(dir); !found(err) {
				t.Fatalf("an error finding: %v", err)
			}
		}},
		{doc, "A failure is reported on standard error with the file and line where there is one, and it wins over findings: the findings of the files that did load are still printed.", func(t *testing.T) {
			t.Helper()
			dir := module(t)
			if err := os.Symlink("nowhere.go", filepath.Join(dir, "broken.go")); err != nil {
				t.Fatal(err)
			}
			out, errOut, err := lintIn(dir)
			if !failed(err) || !strings.Contains(out, "m.go:7:6") || !strings.Contains(errOut, "broken.go") {
				t.Fatalf("got %q %q %v", out, errOut, err)
			}
		}},
		{doc, "A file that cannot be read (a dangling or looping symlink, and with `-fail-unreadable` permission denied): `file:line:col: message`. An unreadable directory fails the run. A malformed `//go:build` line fails its file.", func(t *testing.T) {
			t.Helper()
			cases := map[string]func(dir string){
				"unreadable file": func(dir string) {
					write(t, dir, map[string]string{"x.go": "package m\n"})
					_ = os.Chmod(filepath.Join(dir, "x.go"), 0)
				},
				"dangling link": func(dir string) { _ = os.Symlink("nowhere.go", filepath.Join(dir, "x.go")) },
				"looping link":  func(dir string) { _ = os.Symlink("x.go", filepath.Join(dir, "x.go")) },
				"unreadable dir": func(dir string) {
					write(t, dir, map[string]string{"locked/x.go": "package m\n"})
					_ = os.Chmod(filepath.Join(dir, "locked"), 0)
				},
				"malformed build line": func(dir string) { write(t, dir, map[string]string{"x.go": "//go:build (\n\npackage m\n"}) },
			}
			for name, setup := range cases {
				dir := module(t)
				setup(dir)
				t.Cleanup(func() { _ = os.Chmod(filepath.Join(dir, "locked"), 0o755) })
				if _, _, err := lintIn(dir, "-fail-unreadable"); !failed(err) {
					t.Errorf("%s: %v", name, err)
				}
			}
			skip := module(t)
			write(t, skip, map[string]string{"x.go": "package m\n"})
			_ = os.Chmod(filepath.Join(skip, "x.go"), 0)
			if _, _, err := lintIn(skip); failed(err) {
				t.Errorf("an unreadable file fails the run by default: %v", err)
			}
		}},
		{doc, "A file that does not parse (or holds invalid UTF-8) is not a failure but a finding, as in golangci-lint 2.15.0: the run prints only the `typecheck` findings, on standard output, and exits 1.", func(t *testing.T) {
			t.Helper()
			dir := module(t)
			write(t, dir, map[string]string{"broken.go": brokenFile})
			out, errOut, err := lintIn(dir)
			if !found(err) || !strings.Contains(out, "broken.go:3") || strings.Contains(out, "m.go:7:6") || strings.Contains(errOut, "broken.go") {
				t.Fatalf("got %q %q %v", out, errOut, err)
			}
		}},
		{doc, "What does not fail: a `//nolint` that names nothing (read as a bare directive), a byte order mark at the start of a file, nested modules, `testdata`, `vendor`, and files that start with `.` or `_` (all skipped).", func(t *testing.T) {
			t.Helper()
			dir := t.TempDir()
			write(t, dir, map[string]string{
				"go.mod": "module example.com/m\n\ngo 1.22\n", ".vxlint.yml": "rules: {}\n", "m.go": "// Package m is a fixture.\npackage m\n",
				"bom.go": "\xef\xbb\xbf// Package m is a fixture.\npackage m\n", "nolint.go": "package m\n\n// F is documented.\nfunc F() {} //nolint\n",
				"nested/go.mod": "module example.com/n\n\ngo 1.22\n", "nested/n.go": brokenFile,
				"testdata/t.go": brokenFile, "vendor/v/v.go": brokenFile, ".hidden.go": brokenFile, "_under.go": brokenFile,
			})
			if out, errOut, err := lintIn(dir); err != nil {
				t.Fatalf("got %q %q %v", out, errOut, err)
			}
		}},
		{doc, "`-format` selects the output on standard output: `text` (the default, `file:line:col: message`), `json` (an array of `{file, line, col, rule, severity, message}`), `sarif` (SARIF 2.1.0, see below) or `github` (GitHub Actions annotations, `::error file=...,line=...,col=...,title=rule::message`).", func(t *testing.T) {
			t.Helper()
			dir := module(t)
			out, _, _ := lintIn(dir, "-rules", "doc-comment", "-format", "json")
			var rows []map[string]any
			if err := json.Unmarshal([]byte(out), &rows); err != nil || len(rows) == 0 {
				t.Fatalf("json: %q %v", out, err)
			}
			for _, k := range []string{"file", "line", "col", "rule", "severity", "message"} {
				if _, ok := rows[0][k]; !ok {
					t.Errorf("json row lacks %q: %v", k, rows[0])
				}
			}
			out, _, _ = lintIn(dir, "-rules", "doc-comment", "-format", "github")
			if !strings.HasPrefix(out, "::error file=") || !strings.Contains(out, ",line=7,col=6,title=doc-comment::") {
				t.Fatalf("github: %q", out)
			}
			out, _, _ = lintIn(dir, "-rules", "doc-comment", "-format", "sarif")
			if !strings.Contains(out, `"version": "2.1.0"`) && !strings.Contains(out, `"version":"2.1.0"`) {
				t.Fatalf("sarif: %q", out)
			}
			out, _, _ = lintIn(dir, "-rules", "doc-comment")
			if !strings.Contains(out, "m.go:7:6: exported Missing has no doc comment") {
				t.Fatalf("text: %q", out)
			}
		}},
		{doc, "| `exclude` | Globs of files that are not linted at all, anchored at the folder of the config |", func(t *testing.T) {
			t.Helper()
			dir := module(t)
			write(t, dir, map[string]string{".vxlint.yml": "exclude: [m.go]\n"})
			if out, _, err := lintIn(dir, "-rules", "doc-comment"); err != nil {
				t.Fatalf("got %q %v", out, err)
			}
		}},
		{doc, "generated files always are, and test files are checked unless `tests: false`", func(t *testing.T) {
			t.Helper()
			dir := t.TempDir()
			call := "package m\n\nimport \"fmt\"\n\nfunc F() { fmt.Println() }\n"
			write(t, dir, map[string]string{"go.mod": "module example.com/m\n\ngo 1.22\n", "a.go": call, "a_test.go": call, "gen.go": "// Code generated by hand. DO NOT EDIT.\n\n" + call})
			out, _, err := lintIn(dir, "-rules", "forbid-call")
			if !found(err) || !strings.Contains(out, "a.go:") || !strings.Contains(out, "a_test.go") || strings.Contains(out, "gen.go") {
				t.Fatalf("got %q %v", out, err)
			}
		}},
		{doc, "A bare `//nolint` or `//nolint:all` is reported as unused only when the run sees every linter it enables, that is when a `.golangci.yml` is read and none of its linters is delegated to golangci-lint; otherwise vxlint cannot see what it silences and never reports it.", func(t *testing.T) {
			t.Helper()
			dir := t.TempDir()
			write(t, dir, map[string]string{
				"go.mod": "module example.com/m\n\ngo 1.22\n", ".vxlint.yml": "rules: {nolint-unused: warn}\n",
				"a.go": "package m\n\nfunc A() {} //nolint\n\nfunc B() {} //nolint:all\n",
			})
			if out, _, err := lintIn(dir, "-rules", "nolint-unused"); err != nil || out != "" {
				t.Fatalf("got %q %v", out, err)
			}
		}},
		{doc, "| `-new-from-patch file` | Added by the unified patch in `file` (`git diff` output); untracked files do not count |", func(t *testing.T) {
			t.Helper()
			out, err := lintWithPatch(t, "--- a/m.go\n+++ b/m.go\n@@ -6,0 +7,1 @@\n+func Missing() {}\n")
			if !found(err) || !strings.Contains(out, "m.go:7:6") {
				t.Fatalf("added line: %q %v", out, err)
			}
			out, err = lintWithPatch(t, "--- a/m.go\n+++ b/m.go\n@@ -1,0 +2,1 @@\n+package m\n")
			if err != nil || out != "" {
				t.Fatalf("other line: %q %v", out, err)
			}
		}},
		{doc, "Under a `vxc.yml` or `.vxlint.yml`, vxlint reads both kinds of name. When a `.golangci.yml` drives the run, only golangci-lint linter names count, as in golangci-lint 2.15.0: `//nolint:no-init`, like any name golangci-lint does not know (`//nolint:printf`, `//nolint:S1003`), silences nothing", func(t *testing.T) {
			t.Helper()
			for _, name := range []string{"gochecknoinits", "no-init"} {
				dir := t.TempDir()
				write(t, dir, map[string]string{"go.mod": "module example.com/m\n\ngo 1.22\n", ".vxlint.yml": "rules: {no-init: error}\n", "a.go": "package m\n\nfunc init() {} //nolint:" + name + "\n"})
				if out, _, err := lintIn(dir, "-rules", "no-init"); err != nil || out != "" {
					t.Fatalf("%s under .vxlint.yml: got %q %v", name, out, err)
				}
				write(t, dir, map[string]string{".golangci.yml": "version: \"2\"\nlinters:\n  default: none\n  enable: [gochecknoinits]\n"})
				out, errOut, err := lintIn(dir)
				if kept := found(err) && strings.Contains(out, "a.go:3:1"); kept != (name == "no-init") || strings.Contains(errOut, "unknown linters") != (name == "no-init") {
					t.Fatalf("%s under .golangci.yml: got %q %q %v", name, out, errOut, err)
				}
			}
		}},
		{doc, "and refuses to start on any other unless `-insecure` is given.", func(t *testing.T) {
			t.Helper()
			t.Setenv("VXC_CACHE_TOKEN", "")
			var errOut bytes.Buffer
			err := app.Tool{}.Lint([]string{"cache-server", "-addr", "0.0.0.0:0", "-dir", t.TempDir()}, &errOut, &errOut)
			if err == nil || !strings.Contains(err.Error(), "-insecure") {
				t.Fatalf("cache-server on 0.0.0.0 without a token: %v", err)
			}
		}},
	}
}

func TestReadmeStaticcheckCounts(t *testing.T) {
	readme, err := os.ReadFile(filepath.Join("..", "..", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	count := map[string]int{}
	for name := range typed.Registry {
		if m := regexp.MustCompile(`^(SA|S|ST|QF)\d+$`).FindStringSubmatch(name); m != nil {
			count[m[1]]++
		}
	}
	want := "the " + strconv.Itoa(count["SA"]+count["S"]+count["ST"]+count["QF"]) + " checks of `staticcheck` (" + strconv.Itoa(count["SA"]) + " SA, " + strconv.Itoa(count["S"]) + " S, " + strconv.Itoa(count["ST"]) + " ST and " + strconv.Itoa(count["QF"]) + " QF)"
	if !strings.Contains(string(readme), want) {
		t.Fatalf("README.md no longer says %q", want)
	}
}

func TestDocsStateCoverageCounts(t *testing.T) {
	inv, err := coverage.Load()
	if err != nil {
		t.Fatal(err)
	}
	var linters, formatters, vxfmt int
	byStatus := map[coverage.Status]int{}
	typedNative := 0
	for _, l := range inv.Linters {
		if l.Kind == "formatter" {
			formatters++
			if l.Status == coverage.Vxfmt {
				vxfmt++
			}
			continue
		}
		linters++
		byStatus[l.Status]++
		if l.Types && l.Status == coverage.Native {
			typedNative++
		}
	}
	count, total := map[string]int{}, 0
	for name := range typed.Registry {
		if m := regexp.MustCompile(`^(SA|S|ST|QF)\d+$`).FindStringSubmatch(name); m != nil {
			total++
			count[m[1]]++
		}
	}
	sa := count["SA"]
	if byStatus[coverage.Native] != linters || vxfmt != formatters {
		t.Errorf("native linters %d/%d, vxfmt formatters %d/%d", byStatus[coverage.Native], linters, vxfmt, formatters)
	}
	en := "All " + strconv.Itoa(linters) + " golangci-lint linters run natively"
	pt := "Os " + strconv.Itoa(linters) + " linters do golangci-lint rodam nativamente"
	typedSentence := "including all " + strconv.Itoa(typedNative) + " typed linters"
	split := strconv.Itoa(sa) + " SA, " + strconv.Itoa(count["S"]) + " S, " + strconv.Itoa(count["ST"]) + " ST and " + strconv.Itoa(count["QF"]) + " QF"
	splitPt := strconv.Itoa(sa) + " SA, " + strconv.Itoa(count["S"]) + " S, " + strconv.Itoa(count["ST"]) + " ST e " + strconv.Itoa(count["QF"]) + " QF"
	formatterEn := "vxfmt includes all " + strconv.Itoa(formatters) + " formatters"
	checks := []struct{ doc, want string }{
		{"README.md", en},
		{"README.md", formatterEn},
		{"docs/site/content/docs/guide/index.mdx", "for checking: all " + strconv.Itoa(linters) + " golangci-lint linters run natively"},
		{"docs/site/content/docs/guide/index.pt-br.mdx", "para checar: os " + strconv.Itoa(linters) + " linters do golangci-lint rodam nativamente"},
		{"docs/site/app/lib/ui.ts", en},
		{"docs/site/app/lib/ui.ts", pt},
		{"docs/site/content/docs/guide/linter/index.mdx", "the go vet passes of golangci-lint's `govet`, the " + strconv.Itoa(total) + " checks of staticcheck (" + split + "), the typed linters of golangci-lint under their own names and two Versatile analyzers, with the findings of `go vet`, `staticcheck` and golangci-lint, and a cache per package | [Type-aware linting](/docs/guide/linter/type-aware) |"},
		{"docs/site/content/docs/guide/linter/index.pt-br.mdx", "as " + strconv.Itoa(total) + " verificações do staticcheck (" + splitPt + "), os linters tipados do golangci-lint com os próprios nomes e dois analisadores da Versatile, com os achados de `go vet`, `staticcheck` e golangci-lint, e um cache por pacote | [Análise com tipos](/docs/guide/linter/type-aware) |"},
		{"README.md", typedSentence},
	}
	for _, c := range checks {
		doc, err := os.ReadFile(filepath.Join("..", "..", c.doc))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(spaces(string(doc)), c.want) {
			t.Errorf("%s no longer says %q", c.doc, c.want)
		}
	}
	for _, doc := range []string{"README.md", "docs/site/content/docs/guide/index.mdx", "docs/site/content/docs/guide/index.pt-br.mdx", "docs/site/app/lib/ui.ts"} {
		b, err := os.ReadFile(filepath.Join("..", "..", doc))
		if err != nil {
			t.Fatal(err)
		}
		for _, stale := range []string{"does not replace golangci-lint.", "não substitui o golangci-lint.", "eleven golangci-lint", "onze linters"} {
			if strings.Contains(string(b), stale) {
				t.Errorf("%s still says %q", doc, stale)
			}
		}
	}
}
