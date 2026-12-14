package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/kit/port"
)

const formattersConfig = "version: \"2\"\nlinters:\n  default: none\nformatters:\n  enable: [gci, gofmt, gofumpt, goimports]\n"

type checkCase struct {
	name, src string
	want      []string
}

var checkCases = []checkCase{
	{"a double space in the first declaration", "package fx\n\nfunc f(a []int)  int { return 1 }\n", []string{"gci:3"}},
	{"an import block out of order places the finding on the first line deleted", "package fx\n\nimport (\n\t\"os\"\n\t\"fmt\"\n)\n\nvar _, _ = os.Args, fmt.Sprint\n", []string{"gci:4"}},
	{"a missing blank line places the finding on the line before it", "package fx\n\nvar a = 1\nfunc k() {}\n", []string{"gci:3"}},
	{"a missing blank line after the package clause", "package fx\nvar a = 1\nfunc k() {}\n", []string{"gci:1"}},
	{"two blank lines place the finding on the second", "package fx\n\n\nvar a = 1\n", []string{"gci:3"}},
	{"a run of blank lines places the finding on the second", "package fx\n\nfunc f() {\n\tx := 1\n\n\n\n\t_ = x\n}\n", []string{"gci:6"}},
	{"blank lines at the end of the file", "package fx\n\nvar a = 1\n\n\n", []string{"gci:4"}},
	{"a missing final newline", "package fx\n\nvar a = 1", []string{"gci:3"}},
	{"leading blank lines", "\n\npackage fx\n\nvar a = 1\n", []string{"gci:1"}},
	{"trailing spaces", "package fx\n\nvar a = 1\nvar b = 2   \n", []string{"gci:4", "gofumpt:3"}},
	{"carriage returns", "package fx\r\n\r\nvar a = 1\r\n", []string{"gci:1"}},
	{"gofmt -s simplifies a slice expression", "package fx\n\nfunc f(a []int) {\n\tfor i := range a[:len(a)] {\n\t\t_ = i\n\t}\n}\n", []string{"gofmt:4"}},
	{"goimports merges and sorts single imports", "package fx\n\nimport \"strings\"\nimport \"fmt\"\n\nvar _ = strings.ToLower\nvar _ = fmt.Sprint\n", []string{"gci:3"}},
	{"goimports adds a missing standard import", "package fx\n\nvar _ = strings.ToLower\n", []string{"goimports:2"}},
	{"goimports leaves a spacing difference to gofmt", "package fx\n\nfunc f(a []int)  int { return 1 }\n", []string{"gci:3"}},
	{"goimports leaves an import order gofmt fixes to gofmt", "package fx\n\nimport (\n\t\"os\"\n\t\"fmt\"\n)\n\nvar _, _ = os.Args, fmt.Sprint\n", []string{"gci:4"}},
	{"goimports skips the lines gofmt already reports", "package fx\n\n\nimport (\n\t\"fmt\"\n\t\"os\"\n)\n\nvar _ = fmt.Sprint\n", []string{"gci:3", "goimports:6"}},
	{"goimports unused imports after a gofmt hunk", "package fx\n\n\nimport (\n\t\"fmt\"\n\t\"io\"\n\t\"os\"\n\t\"sort\"\n)\n\n\nvar _io = io.EOF\nvar _sort = sort.Ints\nfunc k(){}\n", []string{"gci:3", "goimports:5"}},
	{"goimports merging imports where gofmt reports the same line", "package fx\n\n\nimport \"os\"\nimport \"io\"\n\nvar _ = io.EOF\nvar _ = os.Args\n", []string{"gci:3"}},
	{"a formatted file", "package fx\n\nvar a = 1\n", []string{}},
	{"gofumpt removes an empty line at the start of a block", "package fx\n\nfunc f() {\n\n\tx := 1\n\t_ = x\n}\n", []string{"gofumpt:4"}},
	{"gofumpt rewrites an octal literal", "package fx\n\nconst o = 0755\n", []string{"gofumpt:3"}},
	{"gofumpt and gci disagree on the standard import group", "package fx\n\nimport (\n\t\"example.com/x\"\n\t\"fmt\"\n)\n\nvar _, _ = fmt.Sprint, x.X\n", []string{"gci:4"}},
	{"gofumpt removes a blank line run in a var block", "package fx\n\nvar (\n\ta = 1\n\n\n\tb = 2\n)\n", []string{"gci:6"}},
	{"gofumpt splits a short variable declaration", "package fx\n\nvar a, b = 1, 2\nvar c int = 3\n", []string{"gofumpt:3"}},
	{"gci moves a third-party import after the standard ones", "package fx\n\nimport (\n\t\"github.com/x/y\"\n\t\"fmt\"\n)\n\nvar _, _ = fmt.Sprint, y.Y\n", []string{"gci:4"}},
	{"gci sorts the sections of an import block", "package fx\n\nimport (\n\t\"fmt\"\n\t\"fx/sub\"\n\t\"github.com/x/y\"\n)\n\nvar _, _, _ = fmt.Sprint, y.Y, sub.S\n", []string{"gci:4", "gofumpt:5"}},
	{"gci collapses blank lines inside a section", "package fx\n\nimport (\n\t\"fmt\"\n\n\n\t\"os\"\n)\n\nvar _, _ = fmt.Sprint, os.Args\n", []string{"gci:5", "gofmt:6"}},
	{"gofumpt and gofmt disagree on a multiline signature", "package fx\n\nfunc f(a int,\n\tb int) {}\n", []string{"gci:4"}},
	{"gci formats a file whose only import is formatted", "package fx\n\nimport \"fmt\"\n\nfunc f()  {\n\tfmt.Println( \"x\" )\n}\n", []string{"gci:5"}},
	{"gofumpt prints adjacent one-line functions as go/format does", "package utils\n\nimport (\n\tapi \"example.com/api\"\n)\n\n// Helper functions for creating pointers.\nfunc StringPtr(s string) *string                                          { return &s }\nfunc Int64Ptr(i int64) *int64                                             { return &i }\nfunc IntPtr(i int) *int                                                   { return &i }\nfunc BoolPtr(b bool) *bool                                                { return &b }\nfunc Int32Ptr(i int32) *int32                                             { return &i }\nfunc WebhookExecResultPtr(r api.WebhookExecResult) *api.WebhookExecResult { return &r }\nfunc WebhookTriggerPtr(t api.Trigger) *api.Trigger                        { return &t }\nfunc PageSizePtr(i int32) *api.PageSize                                   { size := api.PageSize(i); return &size }\nfunc PageNumberPtr(i int32) *api.PageNumber                               { num := api.PageNumber(i); return &num }\n", []string{"gofumpt:16"}},
	{"gci reordering imports does not shift the line of a later gofumpt change", "package fx\n\nimport (\n\t\"os\"\n\n\t\"fmt\"\n\n\n\t\"io\"\n)\n\nvar _, _, _ = os.Args, fmt.Sprint, io.EOF\n\nconst o = 0755\n\nfunc g() {\n\n\t_ = o\n}\n", []string{"gci:4", "gofmt:8", "gofumpt:14"}},
}

func settled(t *testing.T, dir string) []port.Finding {
	t.Helper()
	var all []port.Finding
	for _, name := range checked {
		found, err := Check(dir, filepath.Join(dir, ".golangci.yml"), name, "strict")
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, found...)
	}
	port.SortFindings(all)
	return port.FirstPerFile(port.UniqByLine(all), checked)
}

func reported(dir string, found []port.Finding) []string {
	var out []string
	for _, f := range found {
		out = append(out, strings.TrimPrefix(f.Pos.Filename, dir+string(filepath.Separator))+" "+f.Rule+":"+strconv.Itoa(f.Pos.Line))
	}
	slices.Sort(out)
	return out
}

func checkModule(t *testing.T, config string, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	files["go.mod"] = "module fx\n\ngo 1.22\n"
	files[".golangci.yml"] = config
	for name, body := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestCheckPlacesTheFindingWhereGolangciLintDoes(t *testing.T) {
	for _, c := range checkCases {
		t.Run(c.name, func(t *testing.T) {
			dir := checkModule(t, formattersConfig, map[string]string{"a.go": c.src})
			var want []string
			for _, w := range c.want {
				want = append(want, "a.go "+w)
			}
			slices.Sort(want)
			if got := reported(dir, settled(t, dir)); !slices.Equal(got, want) {
				t.Fatalf("reported %v, want %v", got, want)
			}
		})
	}
}

func TestCheckReportsEveryChangeOfTheFormatterAlone(t *testing.T) {
	dir := checkModule(t, formattersConfig, map[string]string{"a.go": "package fx\n\nvar a  = 1\n\nvar c = 1\nvar d = 1\nvar e = 1\nvar f = 1\nvar g = 1\nvar h = 1\nvar i = 1\n\nvar b  = 2\n"})
	found, err := Check(dir, filepath.Join(dir, ".golangci.yml"), "gofmt", "strict")
	if err != nil {
		t.Fatal(err)
	}
	if got := reported(dir, found); !slices.Equal(got, []string{"a.go gofmt:13", "a.go gofmt:3"}) {
		t.Fatalf("reported %v, want a change at 3 and 13", got)
	}
	if got := reported(dir, settled(t, dir)); !slices.Equal(got, []string{"a.go gci:3"}) {
		t.Fatalf("settled %v, want one gci finding at 3", got)
	}
}

func TestCheckSkipsWhatGolangciLintDoesNotLoad(t *testing.T) {
	const bad = "package fx\n\nfunc f()  {}\n"
	dir := checkModule(t, formattersConfig, map[string]string{
		"keep/a.go":              bad,
		"tagged/a.go":            "//go:build never\n\n" + bad,
		"other_windows_s390x.go": bad,
		"testdata/a.go":          bad,
		"vendor/a.go":            bad,
		"_hidden/a.go":           bad,
		"nested/go.mod":          "module nested\n\ngo 1.22\n",
		"nested/a.go":            bad,
		"gen/a.go":               "// Code generated by x. DO NOT EDIT.\n\n" + bad,
	})
	found, err := Check(dir, filepath.Join(dir, ".golangci.yml"), "gofmt", "strict")
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 || found[0].Pos.Filename != filepath.Join(dir, "keep", "a.go") {
		t.Fatalf("findings %v, want only keep/a.go", found)
	}
}

func TestCheckAppliesTheFormatterSettingsAndExclusions(t *testing.T) {
	config := "version: \"2\"\nformatters:\n  enable: [gofmt, goimports]\n  settings:\n    gofmt:\n      simplify: false\n    goimports:\n      local-prefixes: [fx]\n  exclusions:\n    paths: [skipped/]\n"
	const simplifiable = "package fx\n\nfunc f(a []int) {\n\tfor i := range a[:len(a)] {\n\t\t_ = i\n\t}\n}\n"
	const bad = "package fx\n\nfunc f()  {}\n"
	dir := checkModule(t, config, map[string]string{
		"s.go":         simplifiable,
		"skipped/b.go": bad,
		"i.go":         "package fx\n\nimport (\n\t\"fmt\"\n\n\t\"example.com/x\"\n\t\"fx/sub\"\n)\n\nvar _, _, _ = fmt.Sprint, x.X, sub.S\n",
	})
	gofmtFound, err := Check(dir, filepath.Join(dir, ".golangci.yml"), "gofmt", "strict")
	if err != nil {
		t.Fatal(err)
	}
	if len(gofmtFound) != 0 {
		t.Fatalf("gofmt with simplify off and skipped/ excluded found %v", gofmtFound)
	}
	importsFound, err := Check(dir, filepath.Join(dir, ".golangci.yml"), "goimports", "strict")
	if err != nil {
		t.Fatal(err)
	}
	if len(importsFound) != 1 || filepath.Base(importsFound[0].Pos.Filename) != "i.go" {
		t.Fatalf("goimports with local-prefixes fx found %v, want i.go", importsFound)
	}
}

func TestCheckIsSilentWhenTheFormatterIsNotEnabled(t *testing.T) {
	dir := checkModule(t, "version: \"2\"\nformatters:\n  enable: [gofmt]\n", map[string]string{"a.go": "package fx\n\nimport \"strings\"\nimport \"fmt\"\n\nvar _, _ = strings.ToLower, fmt.Sprint\n"})
	found, err := Check(dir, filepath.Join(dir, ".golangci.yml"), "goimports", "strict")
	if err != nil || len(found) != 0 {
		t.Fatalf("goimports not enabled returned %v, %v", found, err)
	}
}

func TestCheckMatchesGolangciLint(t *testing.T) {
	bin, err := exec.LookPath("golangci-lint")
	if err != nil || testing.Short() {
		t.Skip("golangci-lint is not installed")
	}
	files := map[string]string{}
	for i, c := range checkCases {
		files[filepath.Join("p"+strconv.Itoa(i), "a.go")] = c.src
	}
	matchGolangciLint(t, bin, formattersConfig, files)
}

func TestCheckMatchesGolangciLintWithGolinesAndSwaggo(t *testing.T) {
	bin, err := exec.LookPath("golangci-lint")
	if err != nil || testing.Short() {
		t.Skip("golangci-lint is not installed")
	}
	const cfg = `version: "2"
linters:
  default: none
formatters:
  enable: [golines, swaggo]
  settings:
    golines:
      max-len: 40
      tab-len: 8
      shorten-comments: true
      reformat-tags: false
      chain-split-dots: false
`
	matchGolangciLint(t, bin, cfg, map[string]string{
		"api.go":   "package fx\n\n// Get godoc\n// @Summary   Get one\n// @Router /x [get]\nfunc Get() {}\n",
		"lines.go": "package fx\n\nimport \"fmt\"\n\nvar X = fmt.Sprintf(\"%s %s\", \"aaaaaaaaaaaaaaaaaaaa\", \"bbbbbbbbbbbbbbbbbbbb\")\n",
		"clean.go": "package fx\n\nvar Clean = true\n",
	})
}

func TestCheckSwaggoDiffsAgainstTheAnalyzerBuffer(t *testing.T) {
	const cfg = "version: \"2\"\nlinters:\n  default: none\nformatters:\n  enable: [swaggo]\n"
	files := map[string]string{
		"package.go": "// Package fx describes the API.\n// @title Demo\n// @version 1.0\npackage fx\n",
		"post.go":    "package fx\n\n// Post saves a record.\n// It returns the new key.\n// @Param id path int true \"Key\"\n// @Success 201 {object} string\nfunc Post() {}\n",
		"same.go":    "package fx\n\n// @Summary A\n\nvar Same = 1\n",
		"shrink.go":  "package fx\n\n// @title     Short\n\nvar Shrink = 1\n",
		"grow.go":    "package fx\n\n// Add saves a record.\n// @Description A record\n// @ID add\nfunc Add() {}\n",
	}
	files["large.go"] = strings.ReplaceAll(files["grow.go"], "Add", "Update") + "\n// " + strings.Repeat("x", 600) + "\n"
	dir := checkModule(t, cfg, maps.Clone(files))
	want := []string{"grow.go swaggo:3", "large.go swaggo:4", "package.go swaggo:1", "post.go swaggo:4", "shrink.go swaggo:5"}
	if got := reported(dir, settled(t, dir)); !slices.Equal(got, want) {
		t.Fatalf("reported %v, want %v", got, want)
	}
	if bin, err := exec.LookPath("golangci-lint"); err == nil && !testing.Short() {
		matchGolangciLint(t, bin, cfg, files)
	}
}

func TestCheckMatchesGolangciLintWithGofumptExtraRules(t *testing.T) {
	bin, err := exec.LookPath("golangci-lint")
	if err != nil || testing.Short() {
		t.Skip("golangci-lint is not installed")
	}
	matchGolangciLint(t, bin, gofumptExtraConfig("      extra-rules: true\n"), maps.Clone(gofumptExtraFiles))
}

func matchGolangciLint(t *testing.T, bin, config string, files map[string]string) {
	t.Helper()
	dir := checkModule(t, config+"issues:\n  max-same-issues: 0\n  max-issues-per-linter: 0\n", files)
	cmd := exec.Command(bin, "run", "--allow-parallel-runners", "--output.json.path=stdout", "--show-stats=false", "--path-mode=abs", "./...")
	cmd.Dir = dir
	var out bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	_ = cmd.Run()
	var report struct {
		Issues []struct {
			FromLinter string
			Pos        struct {
				Filename     string
				Line, Column int
			}
		}
	}
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatalf("golangci-lint output: %v: %s %s", err, out.Bytes(), stderr.Bytes())
	}
	var want []string
	for _, i := range report.Issues {
		want = append(want, strings.TrimPrefix(i.Pos.Filename, dir+string(filepath.Separator))+" "+i.FromLinter+":"+strconv.Itoa(i.Pos.Line)+":"+strconv.Itoa(i.Pos.Column))
	}
	var got []string
	for _, f := range settled(t, dir) {
		got = append(got, strings.TrimPrefix(f.Pos.Filename, dir+string(filepath.Separator))+" "+f.Rule+":"+strconv.Itoa(f.Pos.Line)+":"+strconv.Itoa(f.Pos.Column))
	}
	slices.Sort(want)
	slices.Sort(got)
	if !slices.Equal(want, got) {
		t.Fatalf("golangci-lint reports\n%v\nCheck reports\n%v", want, got)
	}
}

func TestCheckFollowsTheGeneratedModeOfTheLintRun(t *testing.T) {
	const bad = "package fx\n\nfunc f()  {}\n"
	dir := checkModule(t, formattersConfig, map[string]string{
		"strictgen.go": "// Code generated by x. DO NOT EDIT.\n\n" + bad,
		"laxgen.go":    "// Code generated by x.\n\n" + bad,
		"plain.go":     bad,
	})
	want := map[string][]string{
		"disable": {"laxgen.go", "plain.go", "strictgen.go"},
		"strict":  {"laxgen.go", "plain.go"},
		"lax":     {"plain.go"},
	}
	for mode, names := range want {
		found, err := Check(dir, filepath.Join(dir, ".golangci.yml"), "gofmt", mode)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, f := range found {
			got = append(got, filepath.Base(f.Pos.Filename))
		}
		if !slices.Equal(got, names) {
			t.Errorf("generated %s: findings %v, want %v", mode, got, names)
		}
	}
}

func removeAll(t *testing.T, path string) {
	t.Helper()
	if err := os.RemoveAll(path); err != nil {
		t.Fatal(err)
	}
}

func writeModFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCheckReportsASymbolicLinkToAGoFile(t *testing.T) {
	dir := checkModule(t, formattersConfig, map[string]string{"a.go": "package fx\n\nfunc f()  {}\n"})
	if err := os.Symlink("a.go", filepath.Join(dir, "alink.go")); err != nil {
		t.Fatal(err)
	}
	found, err := Check(dir, filepath.Join(dir, ".golangci.yml"), "gofmt", "strict")
	if err != nil {
		t.Fatal(err)
	}
	if got := reported(dir, found); !slices.Equal(got, []string{"a.go gofmt:3", "alink.go gofmt:3"}) {
		t.Fatalf("reported %v, want a.go and alink.go", got)
	}
}

var gofumptExtraFiles = map[string]string{
	"g1.go":  "package m\n\nfunc g1(a int, b int) {}\n",
	"g2.go":  "package m\n\nfunc g2(a int /* first */, b int) {}\n",
	"cm.go":  "package m\n\n// cm groups.\nfunc cm(a /* x */ int, b /* y */ int) {}\n\nfunc cm2(a int, /* between */ b int) {}\n\nfunc cm3(a int,\n\t// lead\n\tb int) {}\n",
	"c1.go":  "package m\n\nfunc c1(a int) (n int, err error) {\n\tif a > 0 {\n\t\treturn\n\t}\n\tn = a\n\treturn\n}\n",
	"c2.go":  "package m\n\nfunc c2() (int, error) {\n\tf := func() (x int) {\n\t\tx = 1\n\t\treturn\n\t}\n\treturn f(), nil\n}\n",
	"b1.go":  "package m\n\nimport \"fmt\"\n\nfunc b1() {\n\tfmt.Println(\n\t\t\"a\", \"b\")\n}\n",
	"b2.go":  "package m\n\nimport \"fmt\"\n\nfunc b2() {\n\tfmt.Println(\"a\",\n\t\t\"b\")\n\tfmt.Println(\n\t\t\"a\", // c\n\t\t\"b\") // d\n}\n",
	"n1.go":  "package m\n\nfunc n1(a int, b int32) {}\n\nfunc n1b(a, b int) (x, y string) { return }\n",
	"r1.go":  "package m\n\ntype R struct{}\n\nfunc (r R) r1(a string, b string) (x int, y int) { return 0, 0 }\n",
	"i1.go":  "package m\n\ntype I interface {\n\tM(a int, b int)\n}\n\ntype F func(a int, b int) (x int, y int)\n\nfunc G[T any, U any](a T, b T, c U) {}\n",
	"lit.go": "package m\n\nfunc lit() {\n\t_ = func(u int, v int) (r int, s int) { return }\n\t_ = func(u, v int) {}\n}\n",
	"ps.go":  "package m\n\nimport \"fmt\"\n\nfunc ps(a string, b string) string { return fmt.Sprintf(\"%s\", a) + b }\n\nfunc ps2(x int) (s string) {\n\ts = fmt.Sprintf(\"%d\", x)\n\treturn\n}\n",
}

func gofumptExtraConfig(settings string) string {
	return "version: \"2\"\nlinters:\n  default: none\nformatters:\n  enable: [gofumpt]\n  settings:\n    gofumpt:\n" + settings
}

func TestCheckAppliesGofumptExtraRulesAsGolangciLintDoes(t *testing.T) {
	for _, c := range []struct {
		name, settings string
		want           []string
	}{
		{"extra-rules", "      extra-rules: true\n", []string{"b1.go:7", "b2.go:10", "c1.go:5", "c2.go:6", "cm.go:4", "g1.go:3", "g2.go:3", "i1.go:4", "lit.go:4", "n1.go:5", "ps.go:5", "r1.go:5"}},
		{"group-params", "      extra:\n        group-params: true\n", []string{"cm.go:4", "g1.go:3", "g2.go:3", "i1.go:4", "lit.go:4", "ps.go:5", "r1.go:5"}},
		{"clothe-returns", "      extra:\n        clothe-returns: true\n", []string{"c1.go:5", "c2.go:6", "cm.go:6", "lit.go:4", "n1.go:5", "ps.go:9"}},
		{"balance-calls", "      extra:\n        balance-calls: true\n", []string{"b1.go:7", "b2.go:10", "cm.go:6"}},
		{"none", "      module-path: fx\n", []string{"cm.go:6"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := checkModule(t, gofumptExtraConfig(c.settings), maps.Clone(gofumptExtraFiles))
			var want []string
			for _, w := range c.want {
				file, line, _ := strings.Cut(w, ":")
				want = append(want, file+" gofumpt:"+line)
			}
			slices.Sort(want)
			if got := reported(dir, settled(t, dir)); !slices.Equal(got, want) {
				t.Fatalf("reported %v, want %v", got, want)
			}
		})
	}
}

func TestCheckReportsAGolinesChangeAtTheLongLine(t *testing.T) {
	const long = "package fx\n\nfunc F(aaaaaaaaaaaaaaaaaaaa int, bbbbbbbbbbbbbbbbbbbb int, cccccccccccccccccccc int, dddddddddddddddddddd int, eeeeeeeeeeeeeeeee int) {\n}\n"
	dir := checkModule(t, "version: \"2\"\nlinters:\n  default: none\nformatters:\n  enable: [golines]\n", map[string]string{"a.go": long, "ok.go": "package fx\n"})
	found, err := Check(dir, filepath.Join(dir, ".golangci.yml"), "golines", "strict")
	if err != nil {
		t.Fatal(err)
	}
	if got := reported(dir, found); !slices.Equal(got, []string{"a.go golines:3"}) {
		t.Fatalf("reported %v, want one golines finding at the long line", got)
	}
	if found[0].Message != unformattedMessage {
		t.Fatalf("message %q", found[0].Message)
	}
}

func TestABrokenRewriteRuleFailsTheRunAsGolangciLint(t *testing.T) {
	dir := checkModule(t, "version: \"2\"\nformatters:\n  enable: [gofmt]\n  settings:\n    gofmt:\n      rewrite-rules:\n        - replacement: any\n", map[string]string{"a.go": "package fx\n\nvar a any\n"})
	_, err := Check(dir, filepath.Join(dir, ".golangci.yml"), "gofmt", "strict")
	ae, ok := errors.AsType[*AnalyzerError](err)
	if !ok {
		t.Fatalf("err %v, want an *AnalyzerError", err)
	}
	cause := `gofmt: error while running gofmt: parsing pattern \"\" at 1:1: expected operand, found 'EOF'\n`
	want := `level=warning msg="[runner] Can't run linter goanalysis_metalinter: ` + cause + `"` + "\n" + `level=error msg="Running error: can't run linter goanalysis_metalinter\n` + cause + `"`
	if ae.Text != want || ae.ExitStatus() != 3 {
		t.Fatalf("got %q exit %d, want golangci-lint 2.15.0's\n%q exit 3", ae.Text, ae.ExitStatus(), want)
	}
}
