package app

import (
	"maps"
	"path/filepath"
	"slices"
	"testing"
)

const allFormatters = "version: \"2\"\nlinters:\n  default: none\nformatters:\n  enable: [gci, gofmt, gofumpt, goimports, golines, swaggo]\n"

func TestReproducedListsTheFormattersCheckReportsExactly(t *testing.T) {
	cases := []struct {
		name, config string
		files        map[string]string
		want         []string
	}{
		{"every checked formatter with defaults", allFormatters, nil, []string{"gci", "gofmt", "gofumpt", "goimports", "golines", "swaggo"}},
		{"a formatter that is not enabled", "version: \"2\"\nformatters:\n  enable: [gofmt]\n", nil, []string{"gofmt"}},
		{"gci with custom sections", "version: \"2\"\nformatters:\n  enable: [gci]\n  settings:\n    gci:\n      sections: [standard, prefix(fx), default]\n      custom-order: true\n", nil, []string{"gci"}},
		{"gofumpt with a module path", "version: \"2\"\nformatters:\n  enable: [gofumpt]\n  settings:\n    gofumpt:\n      module-path: fx\n", nil, []string{"gofumpt"}},
		{"gofumpt with extra-rules", "version: \"2\"\nformatters:\n  enable: [gofumpt, gofmt]\n  settings:\n    gofumpt:\n      extra-rules: true\n", nil, []string{"gofmt", "gofumpt"}},
		{"gofumpt with extra group-params", "version: \"2\"\nformatters:\n  enable: [gofumpt]\n  settings:\n    gofumpt:\n      extra:\n        group-params: true\n", nil, []string{"gofumpt"}},
		{"gofumpt with extra clothe-returns", "version: \"2\"\nformatters:\n  enable: [gofumpt]\n  settings:\n    gofumpt:\n      extra:\n        clothe-returns: true\n", nil, []string{"gofumpt"}},
		{"gofumpt with extra balance-calls", "version: \"2\"\nformatters:\n  enable: [gofumpt]\n  settings:\n    gofumpt:\n      extra:\n        balance-calls: true\n", nil, []string{"gofumpt"}},
		{"gofumpt with extra-rules and a module path", "version: \"2\"\nformatters:\n  enable: [gofumpt]\n  settings:\n    gofumpt:\n      module-path: fx\n      extra-rules: true\n", nil, []string{"gofumpt"}},
		{"a gci key golangci-lint v2 does not read", "version: \"2\"\nformatters:\n  enable: [gci, gofmt]\n  settings:\n    gci:\n      unknown-key: true\n      skip-generated: false\n", nil, []string{"gci", "gofmt"}},
		{"gci sections without default", "version: \"2\"\nformatters:\n  enable: [gci, gofmt]\n  settings:\n    gci:\n      sections: [standard, prefix(fx)]\n      custom-order: true\n", nil, []string{"gofmt"}},
		{"gci with an unknown section", "version: \"2\"\nformatters:\n  enable: [gci, gofmt]\n  settings:\n    gci:\n      sections: [standard, bogus, default]\n", nil, []string{"gci", "gofmt"}},
		{"gci with a value golangci-lint refuses to load", "version: \"2\"\nformatters:\n  enable: [gci, gofmt]\n  settings:\n    gci:\n      custom-order: [true]\n", nil, nil},
		{"gitea's formatters with gci custom order and gofumpt extra", "version: \"2\"\nformatters:\n  enable: [gci, gofumpt]\n  settings:\n    gci:\n      custom-order: true\n      sections: [standard, prefix(gitea.dev), blank, default]\n    gofumpt:\n      extra:\n        group-params: true\n", nil, []string{"gci", "gofumpt"}},
		{"a path mode vxfmt does not follow", "version: \"2\"\nrun:\n  relative-path-mode: gitroot\nformatters:\n  enable: [gci, gofmt]\n  exclusions:\n    paths: [a]\n", nil, nil},
		{"gofumpt and gci without a go.mod", allFormatters, map[string]string{"go.mod": ""}, []string{"gofmt", "goimports", "golines", "swaggo"}},
		{"gofumpt with the Go version in run.go and no go.mod", "version: \"2\"\nrun:\n  go: \"1.22\"\nformatters:\n  enable: [gofumpt, gofmt]\n", map[string]string{"go.mod": ""}, []string{"gofmt"}},
		{"gofumpt with a go.mod without a go directive", allFormatters, map[string]string{"go.mod": "module fx\n"}, []string{"gci", "gofmt", "goimports", "golines", "swaggo"}},
		{"gofumpt with a toolchain directive", allFormatters, map[string]string{"go.mod": "module fx\n\ngo 1.18\n\ntoolchain go1.24.1\n"}, []string{"gci", "gofmt", "gofumpt", "goimports", "golines", "swaggo"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			files := map[string]string{"a.go": "package fx\n"}
			for k, v := range c.files {
				files[k] = v
			}
			dir := checkModule(t, c.config, files)
			switch mod, ok := c.files["go.mod"]; {
			case ok && mod == "":
				removeAll(t, filepath.Join(dir, "go.mod"))
			case ok:
				writeModFile(t, filepath.Join(dir, "go.mod"), mod)
			}
			got := Reproduced(dir, filepath.Join(dir, ".golangci.yml"))
			if !slices.Equal(got, c.want) {
				t.Fatalf("Reproduced = %v, want %v", got, c.want)
			}
		})
	}
}

func TestCheckPassesGofumptTheVersionGolangciLintDetects(t *testing.T) {
	const src = "package fx\n\nconst o = 0755\n"
	for _, c := range []struct {
		name, mod, run string
		findings       int
	}{
		{"the go directive", "module fx\n\ngo 1.22\n", "", 1},
		{"a go directive older than octal literals", "module fx\n\ngo 1.12\n", "", 0},
		{"run.go over the go directive", "module fx\n\ngo 1.22\n", "run:\n  go: \"1.12\"\n", 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := checkModule(t, "version: \"2\"\n"+c.run+"formatters:\n  enable: [gofumpt]\n", map[string]string{"a.go": src})
			writeModFile(t, filepath.Join(dir, "go.mod"), c.mod)
			found, err := Check(dir, filepath.Join(dir, ".golangci.yml"), "gofumpt", "strict")
			if err != nil || len(found) != c.findings {
				t.Fatalf("Check = %v, %v; want %d findings", found, err, c.findings)
			}
		})
	}
}

func TestCheckIgnoresAFileGolangciLintCannotLoad(t *testing.T) {
	dir := checkModule(t, formattersConfig, map[string]string{
		"a.go":    "package fx\n\nfunc f()  {}\n",
		"bad.go":  "package fx\n\nfunc (",
		"ok/b.go": "package ok\n\nfunc g()  {}\n",
	})
	found, err := Check(dir, filepath.Join(dir, ".golangci.yml"), "gofumpt", "strict")
	if err != nil {
		t.Fatalf("a syntax error failed the run: %v", err)
	}
	if got := reported(dir, found); !slices.Equal(got, []string{"ok/b.go gofumpt:3"}) {
		t.Fatalf("reported %v, want only the package without the syntax error", got)
	}
}

func TestLangVersionFollowsGolangciLint(t *testing.T) {
	for _, c := range []struct {
		name, mod, run, want string
		ok                   bool
	}{
		{"run.go first", "module fx\n\ngo 1.22\n", "1.20", "1.20", true},
		{"toolchain over the go directive", "module fx\n\ngo 1.22\n\ntoolchain go1.24.1\n", "", "1.24.1", true},
		{"a toolchain release candidate", "module fx\n\ngo 1.22\n\ntoolchain go1.25rc1\n", "", "1.25", true},
		{"the go directive", "module fx\n\ngo 1.22\n", "", "1.22", true},
		{"no directive", "module fx\n", "", "", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			writeModFile(t, filepath.Join(dir, "go.mod"), c.mod)
			if got, ok := langVersion(dir, c.run); got != c.want || ok != c.ok {
				t.Fatalf("langVersion = %q, %v; want %q, %v", got, ok, c.want, c.ok)
			}
		})
	}
}

func TestCheckSkipsCgoFilesWhenCgoIsOff(t *testing.T) {
	const bad = "func f()  {}\n"
	files := map[string]string{
		"c.go": "package fx\n\nimport \"C\"\n\n" + bad,
		"p.go": "package fx\n\n" + bad,
	}
	for _, c := range []struct {
		cgo  string
		want []string
	}{{"0", []string{"p.go gofumpt:3"}}, {"1", []string{"c.go gofumpt:5", "p.go gofumpt:3"}}} {
		t.Run("CGO_ENABLED="+c.cgo, func(t *testing.T) {
			t.Setenv("CGO_ENABLED", c.cgo)
			dir := checkModule(t, formattersConfig, maps.Clone(files))
			found, err := Check(dir, filepath.Join(dir, ".golangci.yml"), "gofumpt", "strict")
			if err != nil {
				t.Fatal(err)
			}
			if got := reported(dir, found); !slices.Equal(got, c.want) {
				t.Fatalf("reported %v, want %v", got, c.want)
			}
		})
	}
}

func TestCheckLoadsTheFilesOfTheConfigBuildTags(t *testing.T) {
	const bad = "func f()  {}\n"
	files := map[string]string{
		"t.go": "//go:build special\n\npackage fx\n\n" + bad,
		"p.go": "package fx\n\n" + bad,
	}
	for _, c := range []struct {
		tags string
		want []string
	}{{"", []string{"p.go gofumpt:3"}}, {"run:\n  build-tags: [special]\n", []string{"p.go gofumpt:3", "t.go gofumpt:5"}}} {
		dir := checkModule(t, "version: \"2\"\n"+c.tags+"formatters:\n  enable: [gofumpt]\n", maps.Clone(files))
		found, err := Check(dir, filepath.Join(dir, ".golangci.yml"), "gofumpt", "strict")
		if err != nil {
			t.Fatal(err)
		}
		if got := reported(dir, found); !slices.Equal(got, c.want) {
			t.Fatalf("tags %q: reported %v, want %v", c.tags, got, c.want)
		}
	}
}

func TestReproducedLeavesWhatItCannotReproduceToGolangciLint(t *testing.T) {
	const head = "version: \"2\"\nformatters:\n  enable: [gofumpt]\n"
	for _, c := range []struct{ name, config string }{
		{"an extra rule gofumpt v0.12.0 does not know", head + "  settings:\n    gofumpt:\n      extra:\n        unknown-rule: true\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := checkModule(t, c.config, map[string]string{"p.go": "package fx\n"})
			if got := Reproduced(dir, filepath.Join(dir, ".golangci.yml")); len(got) != 0 {
				t.Fatalf("Reproduced = %v, want none", got)
			}
		})
	}
}

func TestReproducedKeepsFormattersWithIssuesFix(t *testing.T) {
	dir := checkModule(t, "version: \"2\"\nformatters:\n  enable: [gofumpt]\nissues:\n  fix: true\n", map[string]string{"p.go": "package fx\n"})
	if got := Reproduced(dir, filepath.Join(dir, ".golangci.yml")); !slices.Equal(got, []string{"gofumpt"}) {
		t.Fatalf("Reproduced = %v, want [gofumpt]: vxlint never fixes, so it reports what golangci-lint would without fix", got)
	}
}

func TestReproducedFindsTheGoModAboveARelativeRoot(t *testing.T) {
	dir := checkModule(t, "version: \"2\"\nformatters:\n  enable: [gci, gofumpt]\n", map[string]string{"pkg/p.go": "package pkg\n"})
	t.Chdir(filepath.Join(dir, "pkg"))
	if got := Reproduced(".", filepath.Join("..", ".golangci.yml")); !slices.Equal(got, []string{"gci", "gofumpt"}) {
		t.Fatalf("Reproduced = %v, want [gci gofumpt]", got)
	}
}
