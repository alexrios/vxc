package load_test

import (
	"fmt"
	"go/build"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/vxc/kit/load"
)

type tree map[string]string

func write(t *testing.T, root string, files tree) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func config(t *testing.T, files, cache tree) load.Config {
	t.Helper()
	root := t.TempDir()
	write(t, filepath.Join(root, "m"), files)
	write(t, filepath.Join(root, "cache"), cache)
	return load.Config{
		Dir: filepath.Join(root, "m"), GOROOT: build.Default.GOROOT, GOMODCACHE: filepath.Join(root, "cache"),
		GOOS: runtime.GOOS, GOARCH: runtime.GOARCH, GOWORK: "off", Tests: true, Workers: 2,
	}
}

func byPath(res *load.Result) map[string]*load.Package {
	out := map[string]*load.Package{}
	for _, p := range res.Packages {
		out[p.ImportPath] = p
	}
	return out
}

const modMain = "module example.com/m\n\ngo 1.22\n\nrequire example.com/dep v1.0.0\n"

var depCache = tree{
	"cache/download/example.com/dep/@v/v1.0.0.mod": "module example.com/dep\n\ngo 1.22\n",
	"example.com/dep@v1.0.0/go.mod":                "module example.com/dep\n\ngo 1.22\n",
	"example.com/dep@v1.0.0/dep.go":                "package dep\n\nimport _ \"embed\"\n\n//go:embed data.txt\nvar Data string\n",
	"example.com/dep@v1.0.0/data.txt":              "x",
	"example.com/dep@v1.0.0/dep_windows.go":        "package dep\n",
}

func TestLoadResolvesModulesTestsAndEmbeds(t *testing.T) {
	cfg := config(t, tree{
		"go.mod":        modMain,
		"a/a.go":        "package a\n\nimport \"example.com/dep\"\n\nvar X = dep.Data\n",
		"a/a_test.go":   "package a\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {}\n",
		"a/x_test.go":   "package a_test\n\nimport (\n\t\"testing\"\n\n\t\"example.com/m/a\"\n\t\"example.com/m/b\"\n)\n\nfunc TestX(t *testing.T) { _, _ = a.X, b.Y }\n",
		"b/b.go":        "package b\n\nimport \"example.com/m/a\"\n\nvar Y = a.X\n",
		"testdata/t.go": "package bad\n",
		"_skip/s.go":    "package bad\n",
		"tagged/t.go":   "//go:build never\n\npackage tagged\n",
	}, depCache)
	res, err := load.Load(cfg, "./...")
	if err != nil {
		t.Fatal(err)
	}
	pkgs := byPath(res)
	for _, want := range []string{"example.com/m/a", "example.com/m/a [example.com/m/a.test]", "example.com/m/a_test [example.com/m/a.test]",
		"example.com/m/a.test", "example.com/m/b", "example.com/m/b [example.com/m/a.test]", "example.com/dep", "testing"} {
		if p := pkgs[want]; p == nil || p.Err != nil {
			t.Errorf("%s: %+v", want, p)
		}
	}
	for path, p := range pkgs {
		if strings.Contains(path, "tagged") || strings.Contains(path, "testdata") || strings.Contains(path, "_skip") {
			t.Errorf("%s should not be listed: %+v", path, p)
		}
	}
	dep := pkgs["example.com/dep"]
	if dep.Module == nil || dep.Module.Version != "v1.0.0" || !slices.Equal(dep.EmbedFiles, []string{"data.txt"}) || slices.Contains(dep.GoFiles, "dep_windows.go") {
		t.Errorf("dep = %+v module %+v", dep, dep.Module)
	}
	xtest := pkgs["example.com/m/a_test [example.com/m/a.test]"]
	if !slices.Equal(xtest.Imports, []string{"example.com/m/a [example.com/m/a.test]", "example.com/m/b [example.com/m/a.test]", "testing"}) {
		t.Errorf("xtest imports = %v", xtest.Imports)
	}
	if pkgs["example.com/m/a"].DepOnly || !pkgs["example.com/dep"].DepOnly {
		t.Error("DepOnly is wrong")
	}
}

func TestLoadReportsBrokenSetups(t *testing.T) {
	cases := []struct {
		name    string
		files   tree
		cache   tree
		pattern string
		fatal   bool
		want    string
	}{
		{name: "missing module", files: tree{"go.mod": modMain, "a.go": "package m\n\nimport _ \"example.com/dep\"\n"}, want: "example.com/dep@v1.0.0 is not in the module cache"},
		{name: "unknown import", files: tree{"go.mod": "module example.com/m\n\ngo 1.22\n", "a.go": "package m\n\nimport _ \"example.com/other\"\n"}, want: "no required module provides package example.com/other"},
		{name: "bad go.mod", files: tree{"go.mod": "module example.com/m\n\ngo 1.22\nrequire (\n", "a.go": "package m\n"}, fatal: true, want: "go.mod:"},
		{name: "no go.mod", files: tree{"a.go": "package m\n"}, want: "does not contain main module or its selected dependencies"},
		{name: "missing folder", files: tree{"go.mod": "module example.com/m\n\ngo 1.22\n", "a.go": "package m\n"}, pattern: "./nothere", want: "nothere: directory not found"},
		{name: "inconsistent vendoring", files: tree{"go.mod": modMain, "a.go": "package m\n", "vendor/modules.txt": "# example.com/dep v0.9.0\n## explicit\nexample.com/dep\n"}, fatal: true, want: "inconsistent vendoring"},
		{name: "unpruned graph without go.sum", files: tree{"go.mod": "module example.com/m\n\ngo 1.13\n\nrequire example.com/dep v1.0.0\n", "a.go": "package m\n"}, fatal: true, want: "missing go.sum entry for go.mod file"},
		{name: "replace to a missing directory", files: tree{"go.mod": modMain + "\nreplace example.com/dep => ../nowhere\n", "a.go": "package m\n\nimport _ \"example.com/dep\"\n"}, want: "replacement directory"},
		{name: "import cycle", files: tree{"go.mod": "module example.com/m\n\ngo 1.22\n", "a/a.go": "package a\n\nimport _ \"example.com/m/b\"\n", "b/b.go": "package b\n\nimport _ \"example.com/m/a\"\n"}, want: "import cycle not allowed"},
		{name: "case-insensitive import collision", files: tree{"go.mod": "module example.com/m\n\ngo 1.22\n", "a.go": "package m\n\nimport (\n\t_ \"example.com/m/Foo\"\n\t_ \"example.com/m/foo\"\n)\n", "Foo/f.go": "package foo\n", "foo/f.go": "package foo\n"}, pattern: ".", want: "case-insensitive import collision"},
		{name: "case-insensitive file collision", files: tree{"go.mod": "module example.com/m\n\ngo 1.22\n", "a.go": "package m\n", "A.go": "package m\n"}, want: "case-insensitive file name collision"},
		{name: "internal package of another tree", files: tree{"go.mod": "module example.com/m\n\ngo 1.22\n", "x/internal/i/i.go": "package i\n", "y/y.go": "package y\n\nimport _ \"example.com/m/x/internal/i\"\n"}, pattern: "./y", want: "use of internal package"},
		{name: "standard internal package", files: tree{"go.mod": "module example.com/m\n\ngo 1.22\n", "a.go": "package m\n\nimport _ \"internal/bytealg\"\n"}, want: "use of internal package"},
		{name: "missing std package", files: tree{"go.mod": "module example.com/m\n\ngo 1.22\n", "a.go": "package m\n\nimport _ \"nosuchpkg\"\n"}, want: "not in std"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cfg := config(t, c.files, c.cache)
			pattern := c.pattern
			if pattern == "" {
				pattern = "./..."
			}
			res, err := load.Load(cfg, pattern)
			if c.fatal {
				if err == nil || !strings.Contains(err.Error(), c.want) {
					t.Fatalf("err = %v, want %q", err, c.want)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var errs []string
			for _, p := range res.Packages {
				if p.Err != nil {
					errs = append(errs, p.Err.Error())
				}
			}
			if !slices.ContainsFunc(errs, func(e string) bool { return strings.Contains(e, c.want) }) {
				t.Errorf("errors %q, want one with %q", errs, c.want)
			}
		})
	}
}

func TestLoadReadsVendorAndWorkspaces(t *testing.T) {
	cfg := config(t, tree{
		"go.work":                   "go 1.22\n\nuse (\n\t./one\n\t./two\n)\n",
		"one/go.mod":                "module example.com/one\n\ngo 1.22\n",
		"one/one.go":                "package one\n\nimport (\n\t_ \"example.com/two\"\n\t_ \"example.com/v\"\n)\n",
		"two/go.mod":                "module example.com/two\n\ngo 1.22\n",
		"two/two.go":                "package two\n",
		"vendor/modules.txt":        "# example.com/v v1.2.3\n## explicit; go 1.20\nexample.com/v\n",
		"vendor/example.com/v/v.go": "package v\n",
	}, nil)
	cfg.Dir = filepath.Join(cfg.Dir, "one")
	cfg.GOWORK = ""
	res, err := load.Load(cfg, "./...")
	if err != nil {
		t.Fatal(err)
	}
	pkgs := byPath(res)
	if two := pkgs["example.com/two"]; two == nil || two.Module == nil || !two.Module.Main {
		t.Errorf("two = %+v", two)
	}
	if v := pkgs["example.com/v"]; v == nil || v.Err != nil || v.Module == nil || v.Module.Version != "v1.2.3" || v.Module.GoVersion != "1.20" {
		t.Errorf("v = %+v", v)
	}
}

func TestFromGoEnvReadsTheFlags(t *testing.T) {
	c := load.FromGoEnv(map[string]string{"GOFLAGS": "-mod=vendor --tags=a,b", "CGO_ENABLED": "1", "GOVERSION": "go1.27.3"}, "/x")
	if c.Mod != "vendor" || !slices.Equal(c.Tags, []string{"a", "b"}) || !c.CgoEnabled || c.GOWORK != "off" {
		t.Errorf("config = %+v", c)
	}
}

func TestLoadCacheGivesTheSameResult(t *testing.T) {
	cfg := config(t, tree{"go.mod": modMain, "a.go": "package m\n\nimport _ \"example.com/dep\"\n"}, depCache)
	cfg.CacheDir = t.TempDir()
	var runs [2]*load.Package
	for i := range runs {
		res, err := load.Load(cfg, ".")
		if err != nil {
			t.Fatal(err)
		}
		runs[i] = byPath(res)["example.com/dep"]
	}
	if load.IndexEntries(cfg.CacheDir) == 0 {
		t.Fatal("cache is empty")
	}
	if !slices.Equal(runs[0].GoFiles, runs[1].GoFiles) || !slices.Equal(runs[0].EmbedFiles, runs[1].EmbedFiles) || !slices.Equal(runs[0].Imports, runs[1].Imports) || runs[1].Name != "dep" {
		t.Errorf("cold %+v, warm %+v", runs[0], runs[1])
	}
}

func TestLoadCacheIsKeyedOnTheGoVersion(t *testing.T) {
	cfg := config(t, tree{"go.mod": modMain, "a.go": "package m\n\nimport _ \"example.com/dep\"\n"}, depCache)
	cfg.CacheDir = t.TempDir()
	count := func() int { return load.IndexEntries(cfg.CacheDir) }
	cfg.GoVersion = "go1.27.3"
	if _, err := load.Load(cfg, "."); err != nil {
		t.Fatal(err)
	}
	before := count()
	cfg.GoVersion = "go1.27.4"
	if _, err := load.Load(cfg, "."); err != nil {
		t.Fatal(err)
	}
	if after := count(); after <= before {
		t.Errorf("%d cache entries after a Go patch release, %d before; a new toolchain must not read the old entries", after, before)
	}
}

func TestErrorsLandOnThePackageGoListBlames(t *testing.T) {
	for _, c := range []struct {
		name      string
		files     tree
		blamed    string
		innocent  string
		errSubstr string
	}{
		{"cycle", tree{"a/a.go": "package a\n\nimport _ \"example.com/m/b\"\n", "b/b.go": "package b\n\nimport _ \"example.com/m/a\"\n"},
			"example.com/m/a", "example.com/m/b", "import cycle not allowed"},
		{"local import", tree{"a.go": "package m\n\nimport _ \"./b\"\n", "b/b.go": "package b\n"},
			"example.com/m", "", "local import"},
		{"program", tree{"a.go": "package m\n\nimport _ \"example.com/m/cmd/x\"\n", "cmd/x/main.go": "package main\n\nfunc main() {}\n"},
			"example.com/m", "example.com/m/cmd/x", "is a program"},
		{"test cycle", tree{"a/a.go": "package a\n", "a/a_test.go": "package a\n\nimport _ \"example.com/m/b\"\n", "b/b.go": "package b\n\nimport _ \"example.com/m/a\"\n"},
			"example.com/m/a [example.com/m/a.test]", "example.com/m/a", "import cycle not allowed in test"},
	} {
		t.Run(c.name, func(t *testing.T) {
			files := tree{"go.mod": "module example.com/m\n\ngo 1.22\n"}
			for k, v := range c.files {
				files[k] = v
			}
			res, err := load.Load(config(t, files, nil), "./...")
			if err != nil {
				t.Fatal(err)
			}
			pkgs := byPath(res)
			if p := pkgs[c.blamed]; p == nil || p.Err == nil || !strings.Contains(p.Err.Error(), c.errSubstr) {
				t.Errorf("%s: want an error with %q, got %+v", c.blamed, c.errSubstr, p)
			}
			if p := pkgs[c.innocent]; c.innocent != "" && (p == nil || p.Err != nil) {
				t.Errorf("%s: want no error, got %+v", c.innocent, p)
			}
		})
	}
}

func TestLoadRefusesAModuleThatNeedsANewerGo(t *testing.T) {
	cfg := config(t, tree{"go.mod": "module example.com/m\n\ngo 1.99\n", "a.go": "package m\n"}, nil)
	cfg.GoVersion = "go1.27.3"
	if _, err := load.Load(cfg, "./..."); err == nil || !strings.Contains(err.Error(), "go.mod requires go >= 1.99") {
		t.Errorf("Load = %v, want the go.mod version error go list gives", err)
	}
	cfg.GoVersion = "go1.99.0"
	if _, err := load.Load(cfg, "./..."); err != nil {
		t.Errorf("Load with a new enough Go: %v", err)
	}
}

func TestLoadRaisesTheGoLineUnderModModAsTheGoCommandWritesIt(t *testing.T) {
	cache := tree{
		"cache/download/example.com/dep/@v/v1.0.0.mod": "module example.com/dep\n\ngo 1.23.0\n",
		"example.com/dep@v1.0.0/go.mod":                "module example.com/dep\n\ngo 1.23.0\n",
		"example.com/dep@v1.0.0/dep.go":                "package dep\n",
	}
	files := tree{"go.mod": "module example.com/m\n\ngo 1.23\n\nrequire example.com/dep v1.0.0\n", "a.go": "package m\n\nimport _ \"example.com/dep\"\n"}
	for _, tc := range []struct{ mod, want string }{{"mod", "1.23.0"}, {"", "1.23"}, {"readonly", "1.23"}} {
		cfg := config(t, files, cache)
		cfg.Mod = tc.mod
		res, err := load.Load(cfg, "./...")
		if err != nil {
			t.Fatal(err)
		}
		if got := byPath(res)["example.com/m"].Module.GoVersion; got != tc.want {
			t.Errorf("-mod=%s: main module GoVersion = %q, want %q", tc.mod, got, tc.want)
		}
	}
}

func TestLoadReadsTheWorkspaceAsGoListDoes(t *testing.T) {
	cfg := config(t, tree{"go.work": "go 1.22\n\nuse ./a\n", "a/go.mod": "module example.com/a\n\ngo 1.22\n", "a/a.go": "package a\n"}, nil)
	cfg.GOWORK = ""
	res, err := load.Load(cfg, "./...")
	if err != nil {
		t.Fatal(err)
	}
	if p := byPath(res)["./..."]; p == nil || p.Err == nil || !strings.Contains(p.Err.Error(), "does not contain modules listed in go.work") {
		t.Errorf("./... at a workspace root that is no module: %+v, want go list's pattern error", p)
	}
	cfg = config(t, tree{"go.work": "go 1.22\n\nuse ./nothere\n", "a.go": "package m\n"}, nil)
	cfg.GOWORK = ""
	if _, err := load.Load(cfg, "./..."); err == nil || !strings.Contains(err.Error(), "cannot load module nothere listed in go.work file: open nothere/go.mod") {
		t.Errorf("Load = %v, want go's error naming the missing folder", err)
	}
}

func TestLoadKeepsListingPastAnUnreadableDirectory(t *testing.T) {
	cfg := config(t, tree{"go.mod": "module example.com/m\n\ngo 1.22\n", "a/a.go": "package a\n", "locked/x": "", "zz/z.go": "package z\n"}, nil)
	locked := filepath.Join(cfg.Dir, "locked")
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o750) })
	if _, err := os.ReadDir(locked); err == nil {
		t.Fatal("directory permissions are not enforced here (root)")
	}
	res, err := load.Load(cfg, "./...", "example.com/m/...")
	if err != nil {
		t.Fatal(err)
	}
	got := byPath(res)
	if got["example.com/m/a"] == nil || got["example.com/m/zz"] == nil {
		t.Fatalf("readable packages missing: %v", slices.Collect(func(y func(string) bool) {
			for k := range got {
				y(k)
			}
		}))
	}
	if p := got["./..."]; p == nil || p.Err == nil || p.Err.Error() != "pattern ./...: open locked: permission denied" {
		t.Errorf("local pattern error = %v", p)
	}
	if p := got["example.com/m/locked"]; p == nil || p.Err == nil || !strings.HasSuffix(p.Err.Error(), "locked: permission denied") {
		t.Errorf("locked package = %v", p)
	}
	if p := got["example.com/m/..."]; p == nil || p.Err == nil || !strings.HasPrefix(p.Err.Error(), "pattern example.com/m/...: open /") {
		t.Errorf("import-path pattern error = %v", p)
	}
}

func TestLoadCacheKeysTheGoVersion(t *testing.T) {
	cfg := config(t, tree{"go.mod": "module example.com/m\n\ngo 1.22\n", "a.go": "package m\n\nimport _ \"fakestd\"\n"}, nil)
	cfg.GOROOT, cfg.Tests, cfg.CacheDir = filepath.Join(t.TempDir(), "goroot"), false, t.TempDir()
	write(t, cfg.GOROOT, tree{"src/fakestd/s.go": "package fakestd\n", "src/fakeother/o.go": "package fakeother\n"})
	imports := func(version string) []string {
		cfg.GoVersion = version
		res, err := load.Load(cfg, ".")
		if err != nil {
			t.Fatal(err)
		}
		return byPath(res)["fakestd"].Imports
	}
	_ = imports("go1.27.1")
	write(t, cfg.GOROOT, tree{"src/fakestd/s.go": "package fakestd\n\nimport _ \"fakeother\"\n"})
	if got := imports("go1.27.2"); !slices.Equal(got, []string{"fakeother"}) {
		t.Errorf("after a patch upgrade of GOROOT, fakestd imports %q, want [fakeother]", got)
	}
}

func backdate(t *testing.T, root string) {
	t.Helper()
	old := time.Now().Add(-time.Hour)
	err := filepath.WalkDir(root, func(p string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		return os.Chtimes(p, old, old)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func summary(t *testing.T, cfg load.Config) string {
	t.Helper()
	res, err := load.Load(cfg, "./...")
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, p := range res.Packages {
		fmt.Fprintln(&b, p.ImportPath, p.Name, p.GoFiles, p.CgoFiles, p.TestGoFiles, p.XTestGoFiles, p.Imports, p.TestImports, p.EmbedFiles, p.TestEmbedFiles, p.Err)
	}
	return b.String()
}

var vendored = tree{
	"go.mod":                          modMain,
	"vendor/modules.txt":              "# example.com/dep v1.0.0\n## explicit; go 1.22\nexample.com/dep\n",
	"vendor/example.com/dep/dep.go":   "package dep\n",
	"a.go":                            "package m\n\nimport _ \"example.com/dep\"\n",
	"a_test.go":                       "package m\n\nimport _ \"embed\"\n\n//go:embed d\nvar D string\n",
	"d/one.txt":                       "1",
	"vendor/example.com/dep/data.txt": "x",
}

func TestLoadCachesVendorAndMainModuleDirectories(t *testing.T) {
	cfg := config(t, vendored, nil)
	cfg.Tests, cfg.CacheDir = false, t.TempDir()
	backdate(t, cfg.Dir)
	_ = summary(t, cfg)
	if n := load.IndexEntries(cfg.CacheDir); n != 2 {
		t.Fatalf("cache holds %d entries, want 2: the root and the vendored package", n)
	}
	write(t, cfg.Dir, tree{"b.go": "package m\n"})
	soon := time.Now().Add(time.Hour)
	if err := os.Chtimes(filepath.Join(cfg.Dir, "b.go"), soon, soon); err != nil {
		t.Fatal(err)
	}
	_ = summary(t, cfg)
	if n := load.IndexEntries(cfg.CacheDir); n != 2 {
		t.Errorf("cache holds %d entries after a recent write, want 2: a file younger than two seconds is not cached", n)
	}
}

func TestLoadCacheSeesEveryEditOfAMutableDirectory(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(t *testing.T, cfg *load.Config)
	}{
		{"vendored import added", func(t *testing.T, cfg *load.Config) {
			t.Helper()
			write(t, cfg.Dir, tree{"vendor/example.com/dep/dep.go": "package dep\n\nimport _ \"errors\"\n"})
		}},
		{"vendored file added", func(t *testing.T, cfg *load.Config) {
			t.Helper()
			write(t, cfg.Dir, tree{"vendor/example.com/dep/more.go": "package dep\n\nimport _ \"strings\"\n"})
		}},
		{"vendored file deleted", func(t *testing.T, cfg *load.Config) {
			t.Helper()
			if err := os.Remove(filepath.Join(cfg.Dir, "vendor/example.com/dep/dep.go")); err != nil {
				t.Fatal(err)
			}
		}},
		{"vendored embed added", func(t *testing.T, cfg *load.Config) {
			t.Helper()
			write(t, cfg.Dir, tree{"vendor/example.com/dep/dep.go": "package dep\n\nimport _ \"embed\"\n\n//go:embed data.txt\nvar X string\n"})
		}},
		{"build tag flipped", func(t *testing.T, cfg *load.Config) {
			t.Helper()
			write(t, cfg.Dir, tree{"vendor/example.com/dep/tagged.go": "//go:build special\n\npackage dep\n\nimport _ \"bytes\"\n"})
			backdate(t, cfg.Dir)
			cfg.Tags = []string{"special"}
		}},
		{"root import changed", func(t *testing.T, cfg *load.Config) {
			t.Helper()
			write(t, cfg.Dir, tree{"a.go": "package m\n\nimport _ \"example.com/dep\"\nimport _ \"errors\"\n"})
		}},
		{"embedded file added in a subdirectory", func(t *testing.T, cfg *load.Config) {
			t.Helper()
			write(t, cfg.Dir, tree{"d/two.txt": "2"})
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cfg := config(t, vendored, nil)
			cfg.CacheDir = t.TempDir()
			backdate(t, cfg.Dir)
			_ = summary(t, cfg)
			c.mutate(t, &cfg)
			backdate(t, cfg.Dir)
			warm := summary(t, cfg)
			cfg.CacheDir = ""
			if cold := summary(t, cfg); warm != cold {
				t.Errorf("cached load:\n%s\nuncached load:\n%s", warm, cold)
			}
		})
	}
}

func TestLoadRecordsTheImportMapOfVendoredStandardImports(t *testing.T) {
	cfg := config(t, tree{
		"go.mod": modMain,
		"a/a.go": "package a\n\nimport _ \"net/http\"\n",
	}, depCache)
	res, err := load.Load(cfg, "./...")
	if err != nil {
		t.Fatal(err)
	}
	pkgs := byPath(res)
	http := pkgs["net/http"]
	if http == nil {
		t.Fatal("net/http was not loaded")
	}
	if got := http.ImportMap["golang.org/x/net/http/httpguts"]; got != "vendor/golang.org/x/net/http/httpguts" {
		t.Errorf("ImportMap = %v, want the vendored path for golang.org/x/net/http/httpguts", http.ImportMap)
	}
	if len(pkgs["example.com/m/a"].ImportMap) != 0 {
		t.Errorf("a module package without renamed imports must have no ImportMap: %v", pkgs["example.com/m/a"].ImportMap)
	}
}
