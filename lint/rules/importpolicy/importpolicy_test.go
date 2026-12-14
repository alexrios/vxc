package importpolicy_test

import (
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/kit/port"
	"github.com/versatile-sh/vxc/lint/rules/importpolicy"
)

func findings(t *testing.T, r importpolicy.Rule, path, src string, test bool) []string {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, src, parser.ImportsOnly|parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	r.Check(port.File{AST: f, Src: []byte(src), Path: path, Test: test}, func(pos token.Pos, format string, args ...any) {
		out = append(out, strings.TrimSpace(strings.ReplaceAll(fset.Position(pos).String()+" "+fmt.Sprintf(format, args...), "\n", " ")))
	})
	return out
}

func configure(t *testing.T, o importpolicy.Options) importpolicy.Rule {
	t.Helper()
	r, err := importpolicy.Rule{}.Configure(o)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestSortedNeighbourRule(t *testing.T) {
	r := configure(t, importpolicy.Options{Policies: map[string]importpolicy.Policy{
		"p": {ListMode: "lax", Allow: []string{"a", "a/b"}, Deny: []importpolicy.Denied{{Pkg: "d"}, {Pkg: "d/e"}}},
	}})
	src := "package m\nimport (\n\t_ \"d/f\"\n\t_ \"d/e/x\"\n\t_ \"a/c\"\n)\n"
	got := findings(t, r, "/w/a.go", src, false)
	want := []string{"/w/a.go:4:2 import 'd/e/x' is not allowed from list 'p'"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestRawStringImportKeepsItsBackticks(t *testing.T) {
	r := configure(t, importpolicy.Options{Policies: map[string]importpolicy.Policy{}})
	got := findings(t, r, "/w/a.go", "package m\nimport `fmt`\nimport \"os\"\n", false)
	if len(got) != 1 || !strings.Contains(got[0], "import '`fmt`' is not allowed from list 'Main'") {
		t.Fatalf("got %q", got)
	}
}

func TestRelativeGlobsNeverMatch(t *testing.T) {
	for pattern, want := range map[string]bool{"*.go": false, "a.go": false, "./a.go": false, "**/*.go": true, "**/a.go": true, "!**/a.go": false, "!*.go": true} {
		r := configure(t, importpolicy.Options{Policies: map[string]importpolicy.Policy{"p": {Files: []string{pattern}, Deny: []importpolicy.Denied{{Pkg: "x"}}}}})
		if got := len(findings(t, r, "/w/a.go", "package m\nimport _ \"x\"\n", false)) == 1; got != want {
			t.Errorf("files %q: selected %v, want %v", pattern, got, want)
		}
	}
}

func TestFileSelection(t *testing.T) {
	cases := []struct {
		files []string
		path  string
		test  bool
		want  bool
	}{
		{nil, "/w/a.go", false, true},
		{[]string{"$test"}, "/w/a_test.go", true, true},
		{[]string{"$test"}, "/w/a.go", false, false},
		{[]string{"!$test"}, "/w/a.go", false, true},
		{[]string{"!$all"}, "/w/a.go", false, false},
		{[]string{""}, "/w/a.go", false, false},
		{[]string{"!"}, "/w/a.go", false, true},
		{[]string{"**/a.go", ""}, "/w/a.go", false, true},
		{[]string{"**", "!**/sub/**"}, "/w/sub/a.go", false, false},
		{[]string{"/w/**/a.go"}, "/w/a.go", false, true},
		{[]string{"/w/**/*.go"}, "/w/a.go", false, false},
		{[]string{"/w/**/*.go"}, "/w/sub/a.go", false, true},
		{[]string{"/w/**/?.go"}, "/w/a.go", false, false},
		{[]string{"/w/**/{a,s}.go"}, "/w/sub/s.go", false, true},
		{[]string{"/w/*/*.go"}, "/w/sub/s.go", false, true},
		{[]string{"/w/*/*.go"}, "/w/sub/x/s.go", false, false},
		{[]string{"/w/**/**/a.go"}, "/w/a.go", false, false},
		{[]string{"/w/**/[a].go"}, "/w/sub/a.go", false, true},
	}
	for _, c := range cases {
		r := configure(t, importpolicy.Options{Policies: map[string]importpolicy.Policy{"p": {Files: c.files, Deny: []importpolicy.Denied{{Pkg: "x"}}}}})
		if got := len(findings(t, r, c.path, "package m\nimport _ \"x\"\n", c.test)) == 1; got != c.want {
			t.Errorf("files %q on %s: selected %v, want %v", c.files, c.path, got, c.want)
		}
	}
}

func TestPlaceholdersFollowTheMode(t *testing.T) {
	root := t.TempDir()
	root, _ = filepath.EvalSymlinks(root)
	mod := filepath.Join(root, "mod")
	if err := os.MkdirAll(filepath.Join(mod, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{root, mod} {
		if err := os.WriteFile(filepath.Join(d, "go.mod"), []byte("module m\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if out, err := exec.Command("git", "-C", root, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	t.Chdir(mod)
	file := filepath.ToSlash(filepath.Join(mod, "sub", "s.go"))
	policy := func(pattern string) map[string]importpolicy.Policy {
		return map[string]importpolicy.Policy{"p": {Files: []string{pattern}, Deny: []importpolicy.Denied{{Pkg: "x"}}}}
	}
	selected := func(mode, pattern string) bool {
		r := configure(t, importpolicy.Options{Policies: policy(pattern), RelativePathMode: mode, Dir: root})
		return len(findings(t, r, file, "package m\nimport _ \"x\"\n", false)) == 1
	}
	for _, c := range []struct {
		mode, pattern string
		want          bool
	}{
		{"", "${base-path}/mod/sub/s.go", true},
		{"cfg", "${base-path}/sub/s.go", false},
		{"gomod", "${base-path}/sub/s.go", true},
		{"gomod", "${base-path}/mod/**", false},
		{"wd", "${base-path}/sub/**", true},
		{"gitroot", "${base-path}/mod/sub/s.go", true},
		{"gitroot", "${base-path}/sub/s.go", false},
		{"cfg", "${config-path}/mod/**", true},
		{"gomod", "${config-path}/mod/**", true},
		{"gomod", "${nope}/mod/**", false},
	} {
		if got := selected(c.mode, c.pattern); got != c.want {
			t.Errorf("mode %q pattern %q: selected %v, want %v", c.mode, c.pattern, got, c.want)
		}
	}
}

func TestGitRootKeepsTheWorkingDirectoryOutOfArguments(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script as git")
	}
	bin := t.TempDir()
	script := `#!/bin/sh
[ "$#" = 2 ] && [ "$1" = rev-parse ] && [ "$2" = --show-toplevel ] || exit 1
pwd
`
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	t.Chdir(t.TempDir())
	configure(t, importpolicy.Options{
		Policies:         map[string]importpolicy.Policy{"p": {Deny: []importpolicy.Denied{{Pkg: "x"}}}},
		RelativePathMode: "gitroot",
	})
}

func TestGitRootRejectsAnEmptyGitDirectory(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	_, err := (importpolicy.Rule{}).Configure(importpolicy.Options{
		Policies:         map[string]importpolicy.Policy{"p": {Deny: []importpolicy.Denied{{Pkg: "x"}}}},
		RelativePathMode: "gitroot",
	})
	if err == nil || !strings.Contains(err.Error(), "not inside a git repository") {
		t.Fatalf("expected a missing repository error, got %v", err)
	}
}

func TestConfigurationErrors(t *testing.T) {
	deny := []importpolicy.Denied{{Pkg: "x"}}
	for name, o := range map[string]importpolicy.Options{
		"unknown list mode":   {Policies: map[string]importpolicy.Policy{"p": {ListMode: "bogus", Deny: deny}}},
		"no list":             {Policies: map[string]importpolicy.Policy{"p": {Files: []string{"$all"}}}},
		"empty allow entry":   {Policies: map[string]importpolicy.Policy{"p": {Allow: []string{""}}}},
		"deny without pkg":    {Policies: map[string]importpolicy.Policy{"p": {Deny: []importpolicy.Denied{{Desc: "d"}}}}},
		"unknown path mode":   {Policies: map[string]importpolicy.Policy{"p": {Deny: deny}}, RelativePathMode: "elsewhere"},
		"gitroot outside git": {Policies: map[string]importpolicy.Policy{"p": {Deny: deny}}, RelativePathMode: "gitroot"},
	} {
		if name == "gitroot outside git" {
			t.Chdir(t.TempDir())
		}
		if _, err := (importpolicy.Rule{}).Configure(o); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestMatchesTheDescriptionOfTheDecidingDenyEntry(t *testing.T) {
	r := configure(t, importpolicy.Options{Policies: map[string]importpolicy.Policy{
		"p": {ListMode: "strict", Allow: []string{"a/"}, Deny: []importpolicy.Denied{{Pkg: "a/b", Desc: "  no b  "}, {Pkg: "a/c$"}}},
	}})
	got := findings(t, r, "/w/a.go", "package m\nimport (\n\t\"a/b/x\"\n\t\"a/c\"\n\t\"a/d\"\n\t\"z\"\n)\n", false)
	want := []string{
		"/w/a.go:3:2 import 'a/b/x' is not allowed from list 'p': no b",
		"/w/a.go:4:2 import 'a/c' is not allowed from list 'p'",
		"/w/a.go:6:2 import 'z' is not allowed from list 'p'",
	}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestFixturesHoldTheirWantAnnotations(t *testing.T) {
	r := configure(t, importpolicy.Options{Policies: map[string]importpolicy.Policy{}})
	files, err := filepath.Glob("testdata/src/example.com/m/*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("no fixtures: %v", err)
	}
	want := regexp.MustCompile("// want `([^`]*)`")
	for _, name := range files {
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		expected := map[int]string{}
		for i, line := range strings.Split(string(src), "\n") {
			if m := want.FindStringSubmatch(line); m != nil {
				expected[i+1] = m[1]
			}
		}
		got := map[int]string{}
		for _, f := range findings(t, r, filepath.Join("/w", filepath.Base(name)), string(src), false) {
			parts := regexp.MustCompile(`^(\d+):\d+ (.*)$`).FindStringSubmatch(strings.TrimPrefix(f, "/w/"+filepath.Base(name)+":"))
			line, _ := strconv.Atoi(parts[1])
			got[line] = parts[2]
		}
		if len(got) != len(expected) {
			t.Fatalf("%s: got %v, want %v", name, got, expected)
		}
		for line, text := range expected {
			if got[line] != text {
				t.Errorf("%s:%d: got %q, want %q", name, line, got[line], text)
			}
		}
	}
}

func FuzzRule(f *testing.F) {
	f.Add("package m\nimport \"fmt\"\nimport _ `x`\n")
	f.Add("package m\nimport (\n\ta \"b\"\n\t. \"c/d\"\n)\n")
	r, err := importpolicy.Rule{}.Configure(importpolicy.Options{Policies: map[string]importpolicy.Policy{
		"p": {ListMode: "strict", Allow: []string{"$gostd", "a/b$"}, Deny: []importpolicy.Denied{{Pkg: "a"}, {Pkg: "a/b/c", Desc: "d"}}},
	}})
	if err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, src string) {
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, "a.go", src, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			return
		}
		r.Check(port.File{AST: file, Src: []byte(src), Path: "/w/a.go"}, func(token.Pos, string, ...any) {})
	})
}
