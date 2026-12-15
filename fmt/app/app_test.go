package app_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/vxc/fmt/app"
)

const messy = "package p\n\nimport (\n\t\"os\"\n\t\"fmt\"\n)\n\nfunc F() {\nfmt.Println(os.Args)\n}\n"

const clean = "package p\n\nimport (\n\t\"fmt\"\n\t\"os\"\n)\n\nfunc F() {\n\tfmt.Println(os.Args)\n}\n"

type tree struct {
	t     *testing.T
	dir   string
	cache string
}

func newTree(t *testing.T, files map[string]string) *tree {
	t.Helper()
	dir := t.TempDir()
	files["go.mod"] = "module example.com/m\n\ngo 1.22\n"
	for name, data := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
	return &tree{t: t, dir: dir, cache: t.TempDir()}
}

func (tr *tree) run(stdin string, args ...string) (string, string, error) {
	return tr.runEnv(func(string) string { return "" }, stdin, args...)
}

func (tr *tree) runEnv(getenv func(string) string, stdin string, args ...string) (string, string, error) {
	var out, errOut bytes.Buffer
	args = append([]string{"-cache-dir", tr.cache}, args...)
	err := app.Main(args, strings.NewReader(stdin), &out, &errOut, getenv)
	return out.String(), errOut.String(), err
}

func (tr *tree) read(name string) string {
	data, err := os.ReadFile(filepath.Join(tr.dir, name))
	if err != nil {
		tr.t.Fatal(err)
	}
	return string(data)
}

func TestCheckWithoutPathChecksTheCurrentDirectory(t *testing.T) {
	tr := newTree(t, map[string]string{"a.go": messy, "b.go": clean})
	out, _, err := tr.run("", "-check")
	if !errors.Is(err, app.ErrChanged) || out != "a.go\n" {
		t.Fatalf("-check without a path: %q %v", out, err)
	}
	formatted := newTree(t, map[string]string{"b.go": clean})
	if _, _, err := formatted.run("", "-check"); err != nil {
		t.Fatalf("-check without a path on a formatted tree: %v", err)
	}
}

func TestCheckKeepsStandardInputWithStdinFilenameOrLines(t *testing.T) {
	tr := newTree(t, map[string]string{"b.go": clean})
	if _, _, err := tr.run(messy, "-check", "-stdin-filename", "a.go"); !errors.Is(err, app.ErrChanged) {
		t.Fatalf("-check -stdin-filename on unformatted stdin: %v", err)
	}
	if _, _, err := tr.run(clean, "-check", "-stdin-filename", "a.go"); err != nil {
		t.Fatalf("-check -stdin-filename on formatted stdin: %v", err)
	}
	if _, _, err := tr.run(messy, "-no-config", "-check", "-lines", "1:2"); err != nil {
		t.Fatalf("-check -lines on stdin, range without a change: %v", err)
	}
	if _, _, err := tr.run(messy, "-no-config", "-check", "-lines", "9:9"); !errors.Is(err, app.ErrChanged) {
		t.Fatalf("-check -lines on stdin, range with a change: %v", err)
	}
}

func TestModes(t *testing.T) {
	tr := newTree(t, map[string]string{"a.go": messy, "b.go": clean})
	out, _, err := tr.run("", "-l", ".")
	if err != nil || out != "a.go\n" {
		t.Fatalf("-l: %q %v", out, err)
	}
	out, _, err = tr.run("", "-check", ".")
	if !errors.Is(err, app.ErrChanged) || out != "a.go\n" {
		t.Fatalf("-check: %q %v", out, err)
	}
	out, _, err = tr.run("", "-d", ".")
	if !errors.Is(err, app.ErrChanged) || !strings.HasPrefix(out, "diff a.go.orig a.go\n--- a.go.orig\n+++ a.go\n") {
		t.Fatalf("-d: %q %v", out, err)
	}
	out, _, err = tr.run("", "a.go")
	if err != nil || out != clean {
		t.Fatalf("print: %q %v", out, err)
	}
	if tr.read("a.go") != messy {
		t.Fatal("a read-only mode wrote the file")
	}
	out, _, err = tr.run("", "-l", "-w", ".")
	if err != nil || out != "a.go\n" || tr.read("a.go") != clean {
		t.Fatalf("-l -w: %q %v", out, err)
	}
	if _, _, err := tr.run("", "-check", "."); err != nil {
		t.Fatalf("-check after -w: %v", err)
	}
}

func TestIgnoreGoModUsesTheRunModuleGoVersion(t *testing.T) {
	const cfg = "enable:\n  - gofumpt\nsettings:\n  gofumpt:\n    ignore-go-mod: true\n"
	const octal = "package p\n\nconst m = 0755\n"
	for _, c := range []struct{ name, mod, want string }{
		{"go 1.22 rewrites the octal literal", "module example.com/m\n\ngo 1.22\n", "package p\n\nconst m = 0o755\n"},
		{"go 1.12 keeps the octal literal", "module example.com/m\n\ngo 1.12\n", octal},
		{"a newer toolchain line wins over go 1.12", "module example.com/m\n\ngo 1.12\n\ntoolchain go1.22.0\n", "package p\n\nconst m = 0o755\n"},
		{"an older toolchain line wins over go 1.22", "module example.com/m\n\ngo 1.22\n\ntoolchain go1.12.0\n", octal},
		{"toolchain default falls through to the go line", "module example.com/m\n\ngo 1.22\n\ntoolchain default\n", "package p\n\nconst m = 0o755\n"},
		{"no go.mod rewrites the octal literal", "", "package p\n\nconst m = 0o755\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			tr := newTree(t, map[string]string{".vxfmt.yml": cfg, "a.go": octal})
			if c.mod == "" {
				if err := os.Remove(filepath.Join(tr.dir, "go.mod")); err != nil && !os.IsNotExist(err) {
					t.Fatal(err)
				}
			} else if err := os.WriteFile(filepath.Join(tr.dir, "go.mod"), []byte(c.mod), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, _, err := tr.run("", "-w", "."); err != nil {
				t.Fatal(err)
			}
			if got := tr.read("a.go"); got != c.want {
				t.Fatalf("a.go = %q, want %q", got, c.want)
			}
		})
	}
}

func TestCacheSkipsUnchangedFilesAndSeesEdits(t *testing.T) {
	tr := newTree(t, map[string]string{"a.go": clean, "b.go": clean})
	_, stats, err := tr.run("", "-check", "-stats", ".")
	if err != nil || !strings.Contains(stats, "cached=0") {
		t.Fatalf("first run: %q %v", stats, err)
	}
	_, stats, err = tr.run("", "-check", "-stats", ".")
	if err != nil || !strings.Contains(stats, "cached=2") {
		t.Fatalf("second run: %q %v", stats, err)
	}
	if err := os.WriteFile(filepath.Join(tr.dir, "a.go"), []byte(messy), 0o600); err != nil {
		t.Fatal(err)
	}
	out, _, err := tr.run("", "-check", ".")
	if !errors.Is(err, app.ErrChanged) || out != "a.go\n" {
		t.Fatalf("edit not seen: %q %v", out, err)
	}
	_, stats, _ = tr.run("", "-check", "-stats", "-enable", "gofmt,gofumpt", ".")
	if !strings.Contains(stats, "cached=0") {
		t.Fatalf("another config reused the cache: %q", stats)
	}
}

func TestStdinFormatsAFragment(t *testing.T) {
	tr := newTree(t, map[string]string{})
	out, _, err := tr.run("x  :=  1\n")
	if err != nil || out != "x := 1\n" {
		t.Fatalf("got %q %v", out, err)
	}
	if _, _, err := tr.run("", "-w"); err == nil {
		t.Fatal("-w with stdin accepted")
	}
}

func TestSyntaxErrorFailsOnlyThatFile(t *testing.T) {
	tr := newTree(t, map[string]string{"bad.go": "package p\nfunc {\n", "a.go": messy})
	out, errOut, err := tr.run("", "-l", ".")
	if !errors.Is(err, app.ErrFailed) || out != "a.go\n" || !strings.Contains(errOut, "bad.go:2:6") {
		t.Fatalf("got %q %q %v", out, errOut, err)
	}
}

func TestGeneratedFilesFollowTheExclusionMode(t *testing.T) {
	gen := "// Code generated by hand. DO NOT EDIT.\n\n" + messy
	lax := "// This file is autogenerated file by a tool.\n\n" + messy
	tr := newTree(t, map[string]string{"gen.go": gen, "lax.go": lax})
	for _, tc := range []struct{ mode, want string }{
		{"lax", ""},
		{"strict", "lax.go\n"},
		{"disable", "gen.go\nlax.go\n"},
	} {
		cfg := filepath.Join(t.TempDir(), "c.yml")
		if err := os.WriteFile(cfg, []byte("enable: [gofmt]\nexclusions:\n  generated: "+tc.mode+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		out, _, err := tr.run("", "-config", cfg, "-l", ".")
		if err != nil || out != tc.want {
			t.Errorf("%s: %q %v", tc.mode, out, err)
		}
		if out, _, err := tr.run("", "-config", cfg, "-l", "gen.go", "lax.go"); err != nil || out != tc.want {
			t.Errorf("%s: named generated files %q %v, want the walk's %q", tc.mode, out, err, tc.want)
		}
		if out, _, err := tr.run("", "-no-config", "-l", "gen.go", "lax.go"); err != nil || out != "gen.go\nlax.go\n" {
			t.Errorf("%s: named generated files with no configuration %q %v, want both formatted", tc.mode, out, err)
		}
	}
}

func TestWalkSkipsWhatGolangciSkips(t *testing.T) {
	tr := newTree(t, map[string]string{
		"vendor/v.go": messy, "testdata/t.go": messy, "node_modules/n.go": messy, ".hidden/h.go": messy, "_x/u.go": messy, "sub/s.go": messy,
	})
	out, _, err := tr.run("", "-l", ".")
	if err != nil || out != "_x/u.go\nsub/s.go\n" {
		t.Fatalf("got %q %v", out, err)
	}
	out, _, _ = tr.run("", "-l", "vendor/v.go")
	if out != "vendor/v.go\n" {
		t.Fatalf("an explicit file was skipped: %q", out)
	}
}

func TestPackagePatternsWalkAsGolangciLintFmt(t *testing.T) {
	tr := newTree(t, map[string]string{"a.go": messy, "sub/s.go": messy, "vendor/v.go": messy, "testdata/t.go": messy})
	for arg, want := range map[string]string{"./...": "a.go\nsub/s.go\n", "...": "a.go\nsub/s.go\n", "./sub/...": "sub/s.go\n", "sub/...": "sub/s.go\n"} {
		if out, _, err := tr.run("", "-l", arg); err != nil || out != want {
			t.Errorf("-l %s: %q %v, want %q", arg, out, err, want)
		}
	}
	if _, _, err := tr.run("", "-l", "./nope/..."); err == nil {
		t.Error("a pattern under a missing directory was accepted")
	}
}

func TestConfigErrors(t *testing.T) {
	tr := newTree(t, map[string]string{"a.go": clean, ".vxfmt.yml": "enable: [gofmt, nope]\n"})
	if _, _, err := tr.run("", "-l", "."); err == nil || !strings.Contains(err.Error(), "nope") {
		t.Fatalf("unknown formatter accepted: %v", err)
	}
	if _, _, err := tr.run("", "-no-config", "-check", "-d", "."); err == nil {
		t.Fatal("-check with -d accepted")
	}
	if _, _, err := tr.run("", "-no-config", "-l", "missing"); err == nil {
		t.Fatal("a missing path was accepted")
	}
}

func TestLinesKeepsOnlyChangesInTheRange(t *testing.T) {
	two := "package p\n\nfunc A() {\nx:=1\n_ = x\n}\n\nfunc B() {\ny:=2\n_ = y\n}\n"
	tr := newTree(t, map[string]string{"a.go": two})
	out, _, err := tr.run("", "-no-config", "-lines", "3:6", "a.go")
	if err != nil || out != "package p\n\nfunc A() {\n\tx := 1\n\t_ = x\n}\n\nfunc B() {\ny:=2\n_ = y\n}\n" {
		t.Fatalf("got %q %v", out, err)
	}
	if _, _, err := tr.run("", "-no-config", "-lines", "3:6", "a.go", "a.go"); err == nil {
		t.Fatal("-lines with two files accepted")
	}
	if _, _, err := tr.run("", "-no-config", "-lines", "5:2", "a.go"); err == nil {
		t.Fatal("an empty range accepted")
	}
}

func TestUnreadableDirectoryEndsTheWalkAfterTheFilesBeforeIt(t *testing.T) {
	tr := newTree(t, map[string]string{"a/a.go": messy, "locked/x": "", "z/z.go": messy})
	if err := os.Chmod("locked", 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(tr.dir, "locked"), 0o750) })
	if _, err := os.ReadDir("locked"); err == nil {
		t.Fatal("directory permissions are not enforced here (root)")
	}
	out, errOut, err := tr.run("", "-l", ".")
	if !errors.Is(err, app.ErrFailed) || out != "a/a.go\n" || errOut != "open locked: permission denied\n" {
		t.Fatalf("got %q %q %v, want gofmt's: a/a.go, the error, exit 2", out, errOut, err)
	}
}

func TestCacheAnswersAListOfAnUnformattedFileAndNothingElse(t *testing.T) {
	tr := newTree(t, map[string]string{"a.go": messy, "b.go": clean})
	out, stats, _ := tr.run("", "-l", "-stats", ".")
	if out != "a.go\n" || !strings.Contains(stats, "cached=0") || !strings.Contains(stats, "changed=1") {
		t.Fatalf("first run: %q %q", out, stats)
	}
	out, stats, _ = tr.run("", "-l", "-stats", ".")
	if out != "a.go\n" || !strings.Contains(stats, "cached=2") || !strings.Contains(stats, "changed=1") {
		t.Fatalf("second run: %q %q", out, stats)
	}
	out, _, err := tr.run("", "-d", ".")
	if !errors.Is(err, app.ErrChanged) || !strings.Contains(out, "+++ a.go\n") {
		t.Fatalf("-d reused a listing: %q %v", out, err)
	}
	if _, _, err := tr.run("", "-w", "."); err != nil || tr.read("a.go") != clean {
		t.Fatalf("-w: %v %q", err, tr.read("a.go"))
	}
	if out, _, err := tr.run("", "-l", "."); err != nil || out != "" {
		t.Fatalf("after -w: %q %v", out, err)
	}
	if err := os.WriteFile(filepath.Join(tr.dir, "a.go"), []byte(messy), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, _, _ := tr.run("", "-l", "."); out != "a.go\n" {
		t.Fatalf("edit not seen: %q", out)
	}
}

func TestCacheSeesASameSizeEditWithTheMtimeSetBack(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("the cache reads the change time on linux and darwin only")
	}
	const formatted, unformatted = "package p\n\nvar x = 1\n", "package p\n\nvar x =1 \n"
	old := time.Now().Add(-time.Hour)
	for _, flip := range [][2]string{{formatted, unformatted}, {unformatted, formatted}} {
		tr := newTree(t, map[string]string{"a.go": flip[0]})
		if err := os.Chtimes("a.go", old, old); err != nil {
			t.Fatal(err)
		}
		first, _, _ := tr.run("", "-no-config", "-l", ".")
		time.Sleep(50 * time.Millisecond)
		if err := os.WriteFile("a.go", []byte(flip[1]), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes("a.go", old, old); err != nil {
			t.Fatal(err)
		}
		second, _, _ := tr.run("", "-no-config", "-l", ".")
		if first == second {
			t.Errorf("%q then %q, same size and mtime: both runs listed %q", flip[0], flip[1], first)
		}
	}
}

func TestCacheKeepsNamedAndWalkedVerdictsOfAGeneratedFileApart(t *testing.T) {
	gen := "// Code generated by hand. DO NOT EDIT.\n\npackage p\n\nfunc F() {\n\n\tprintln()\n}\n"
	tr := newTree(t, map[string]string{"gen.go": gen, ".vxfmt.yml": "enable: [gofumpt]\nexclusions:\n  generated: disable\n"})
	if out, _, err := tr.run("", "-l", "."); err != nil || out != "" {
		t.Fatalf("walk: %q %v, want gofumpt to leave a walked generated file to gofmt", out, err)
	}
	if out, _, err := tr.run("", "-l", "gen.go"); err != nil || out != "gen.go\n" {
		t.Fatalf("named after walk: %q %v, want gen.go listed", out, err)
	}
}

func TestCacheKeysGofumptSplitLongLines(t *testing.T) {
	long := "package p\n\nfunc L(" + strings.Repeat("aaaaaaaaaa int, ", 11) + "z int) {\n}\n"
	tr := newTree(t, map[string]string{"l.go": long, ".vxfmt.yml": "enable: [gofumpt]\n"})
	if out, _, err := tr.run("", "-l", "."); err != nil || out != "" {
		t.Fatalf("split off: %q %v", out, err)
	}
	t.Setenv("GOFUMPT_SPLIT_LONG_LINES", "on")
	if out, _, err := tr.runEnv(os.Getenv, "", "-l", "."); err != nil || out != "l.go\n" {
		t.Fatalf("split on after a cached run: %q %v, want l.go listed", out, err)
	}
}

func TestVxcYmlFmtSection(t *testing.T) {
	tr := newTree(t, map[string]string{".git/HEAD": "", "a.go": clean, "vxc.yml": "fmt:\n  enable: [gofmt, nope]\n"})
	if _, _, err := tr.run("", "-l", "."); err == nil || !strings.Contains(err.Error(), "nope") {
		t.Fatalf("the fmt: section was not read: %v", err)
	}
	if err := os.WriteFile("vxc.yml", []byte("fmt:\n  enabel: [gofmt]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := tr.run("", "-l", "."); err == nil || !strings.Contains(err.Error(), `vxc.yml:2: fmt: unknown key "enabel"; did you mean "enable"?`) {
		t.Fatalf("misspelled key: %v", err)
	}
	if err := os.WriteFile("vxc.yml", []byte("lint: {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(".vxfmt.yaml", []byte("enable: [gofmt]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, errOut, err := tr.run("", "-explain-config", "-l", ".")
	if err != nil || !strings.Contains(errOut, "vxfmt: config "+filepath.Join(tr.dir, ".vxfmt.yaml")) {
		t.Fatalf("a vxc.yml without fmt: keeps the per-tool file: %q %v", errOut, err)
	}
	if err := os.WriteFile(".vxfmt.yml", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := tr.run("", "-l", "."); err == nil || !strings.Contains(err.Error(), "keep one") {
		t.Fatalf("both spellings: %v", err)
	}
}

func TestGoimportsRunLeavesNoGoroutineAndReadsSiblings(t *testing.T) {
	files := map[string]string{
		"vars.go": "package p\n\nvar table = map[string]int{}\n",
		"b.go":    "package p\n\nimport \"strings\"\n\nfunc B() string { return strings.ToUpper(\"b\") }\n",
		"c.go":    "package p\n\nfunc C() int { return len(table) + len(strings.Fields(\"c\")) }\n",
	}
	for i := range 8 {
		files["f"+strconv.Itoa(i)+".go"] = "package p\n\nfunc F" + strconv.Itoa(i) + "() int { return len(table) }\n"
	}
	tr := newTree(t, files)
	before := runtime.NumGoroutine()
	out, _, err := tr.run("", "-no-cache", "-enable", "goimports", "-l", ".")
	if err != nil || out != "c.go\n" {
		t.Fatalf("-l: %q %v", out, err)
	}
	if _, _, err := tr.run("", "-no-cache", "-enable", "goimports", "-w", "."); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(tr.read("c.go"), "import \"strings\"") {
		t.Fatalf("missing import not added from the sibling: %q", tr.read("c.go"))
	}
	deadline := time.Now().Add(2 * time.Second)
	for runtime.NumGoroutine() > before && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if n := runtime.NumGoroutine(); n > before {
		t.Fatalf("goroutines: %d before the runs, %d after", before, n)
	}
}

func TestGolangciFormattersAreReadWithoutAVxfmtFile(t *testing.T) {
	src := "package p\n\nimport (\n\t\"example.com/m/z\"\n\t\"fmt\"\n\t\"github.com/x/y\"\n)\n\nvar _ = fmt.Sprint\nvar _ = y.X\nvar _ = z.A\n"
	cfg := "version: \"2\"\nformatters:\n  enable: [goimports]\n  settings:\n    goimports:\n      local-prefixes: [example.com/m]\n"
	tr := newTree(t, map[string]string{"a.go": src, ".golangci.yml": cfg})
	out, _, err := tr.run("", "a.go")
	if err != nil || !strings.Contains(out, "\"fmt\"\n\n\t\"github.com/x/y\"\n\n\t\"example.com/m/z\"") {
		t.Fatalf("the golangci goimports local-prefixes was not read: %q %v", out, err)
	}
}

func TestGolangciConfigWithoutAFormatterIsReadAsPlainGofmtWithItsExclusions(t *testing.T) {
	src := "package p\n\ntype T struct{}\n\nvar V  = []T{T{}}\n\nvar W interface{}\n"
	cfg := "version: \"2\"\nformatters:\n  exclusions:\n    paths: ['^gen/']\n  settings:\n    gofmt:\n      simplify: true\n      rewrite-rules:\n        - pattern: 'interface{}'\n          replacement: 'any'\n"
	tr := newTree(t, map[string]string{"a.go": src, "gen/b.go": src, ".golangci.yml": cfg})
	out, _, err := tr.run("", "-l", ".")
	if !errors.Is(err, app.ErrChanged) && err != nil {
		t.Fatal(err)
	}
	if out != "a.go\n" {
		t.Fatalf("golangci-lint fmt formats a.go and skips the excluded gen/: listed %q", out)
	}
	out, _, err = tr.run("", "a.go")
	want := "package p\n\ntype T struct{}\n\nvar V = []T{T{}}\n\nvar W interface{}\n"
	if err != nil || out != want {
		t.Fatalf("golangci-lint fmt formats with go/format alone here, without -s or rewrite rules: %q %v", out, err)
	}
}

func TestGofmtRewriteKeepsArrowsInsideExpressions(t *testing.T) {
	const cfg = `version: "2"
formatters:
  enable: [gofmt]
  settings:
    gofmt:
      rewrite-rules:
        - pattern: '"a->b"'
          replacement: '"b->a"'
`
	tr := newTree(t, map[string]string{".golangci.yml": cfg, "a.go": "package a\n\nconst S = \"a->b\"\n"})
	out, stderr, err := tr.run("", "a.go")
	if err != nil || stderr != "" || out != "package a\n\nconst S = \"b->a\"\n" {
		t.Fatalf("got %q, stderr %q, err %v", out, stderr, err)
	}
}

const brokenRewriteConfig = "version: \"2\"\nformatters:\n  enable: [gofmt, goimports]\n  settings:\n    gofmt:\n      rewrite-rules:\n        - pattern: interface{}\n        - pattern: a b\n          replacement: x\n"

func TestABrokenRewriteRuleWarnsAndSkipsGofmtAsGolangciLintFmt(t *testing.T) {
	tr := newTree(t, map[string]string{".golangci.yml": brokenRewriteConfig, "a/a.go": "package a\nfunc F() interface{} { return nil }\n", "b/b.go": "package b\n\nfunc G()  {   }\n"})
	out, errOut, err := tr.run("", "-d", ".")
	if !errors.Is(err, app.ErrChanged) {
		t.Fatalf("err %v: golangci-lint fmt --diff exits 1 on a change", err)
	}
	wantOut := "diff a/a.go.orig a/a.go\n--- a/a.go.orig\n+++ a/a.go\n@@ -1,2 +1,3 @@\n package a\n+\n func F() interface{} { return nil }\n" +
		"diff b/b.go.orig b/b.go\n--- b/b.go.orig\n+++ b/b.go\n@@ -1,3 +1,3 @@\n package b\n \n-func G()  {   }\n+func G() {}\n"
	warn := func(f string) string {
		return `level=warning msg="(gofmt) formatting file ` + f + `: parsing replacement \"\" at 1:1: expected operand, found 'EOF'\n"` + "\n"
	}
	if out != wantOut || errOut != warn("a/a.go")+warn("b/b.go") {
		t.Fatalf("golangci-lint 2.15.0 fmt --diff prints\n%s%s\ngot\n%s%s", wantOut, warn("a/a.go")+warn("b/b.go"), out, errOut)
	}
}

func TestGofumptExtraRulesWarnsOncePerGolangciRun(t *testing.T) {
	tr := newTree(t, map[string]string{
		".golangci.yml": "version: \"2\"\nformatters:\n  enable: [gofumpt]\n  settings:\n    gofumpt: {extra-rules: true}\n",
		"a.go":          "package a\n",
		"b.go":          "package a\n",
	})
	_, stderr, err := tr.run("", "-w", ".")
	const want = "level=warning msg=\"[formatter] gofumpt: `extra-rules` is deprecated, please use `extra.group-params` and `extra.clothe-returns` instead.\"\n"
	if err != nil || stderr != want {
		t.Fatalf("err %v, stderr %q, want %q", err, stderr, want)
	}
}

func TestGolangciPathExclusionsAreRelativeToTheConfigFromASubdirectory(t *testing.T) {
	tr := newTree(t, map[string]string{
		"skip/a.go":     messy,
		"keep/b.go":     messy,
		".golangci.yml": "version: \"2\"\nformatters:\n  enable: [gofmt]\n  exclusions:\n    paths: [skip]\n",
	})
	t.Chdir(filepath.Join(tr.dir, "keep"))
	out, _, err := tr.run("", "-l", "../skip/a.go", "b.go")
	if err != nil || out != "b.go\n" {
		t.Fatalf("got %q %v", out, err)
	}
}
