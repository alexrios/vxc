package fileheader_test

import (
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/kit/port"
	"github.com/versatile-sh/vxc/lint/rules/fileheader"
)

func check(tb testing.TB, o fileheader.Options, src string) string {
	tb.Helper()
	rule, err := fileheader.Rule{}.Configure(o)
	if err != nil {
		tb.Fatal(err)
	}
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "a.go", src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		tb.Fatal(err)
	}
	var out []string
	rule.Check(port.File{AST: f, Src: []byte(src), Path: "a.go"}, func(pos token.Pos, format string, args ...any) {
		p := fset.Position(pos)
		out = append(out, fmt.Sprintf("%d:%d: %s", p.Line, p.Column, fmt.Sprintf(format, args...)))
	})
	return strings.Join(out, "\n")
}

func TestHeaderForms(t *testing.T) {
	two := fileheader.Options{Template: "ABCDE\nFGH"}
	for _, c := range []struct{ name, src, want string }{
		{"match", "// ABCDE\n// FGH\n\npackage p\n", ""},
		{"no comment", "package p\n", "1:1: Missed header for check"},
		{"comment after the package clause", "package p // ABCDE\n", "1:1: Missed header for check"},
		{"package doc is the header", "// ABCDE\n// FGH\npackage p\n", ""},
		{"trailing blanks and CRLF", "// ABCDE  \r\n// FGH\t\r\n\r\npackage p\r\n", ""},
		{"leading blanks of the first line", "//   ABCDE\n// FGH\n\npackage p\n", ""},
		{"interior indentation is text", "// ABCDE\n//   FGH\n\npackage p\n", "2:4: Actual:   FGH\nExpected:FGH"},
		{"a go directive is not header text", "// ABCDE\n//go:generate x\n// FGH\n\npackage p\n", ""},
		{"only directives: silent", "//go:build !windows\n\npackage p\n", ""},
		{"directive then wrong text: silent", "//go:build !windows\n\n// WRONG\n\npackage p\n", ""},
		{"empty line comment: silent", "//\n\npackage p\n", ""},
		{"empty block: missed header", "/**/\n\npackage p\n", "1:1: Missed header for check"},
		{"only the first group", "// ABCDE\n\n// FGH\n\npackage p\n", "1:9: Missed string: \nFGH"},
		{"block first: only the block", "/* ABCDE */\n// FGH\n\npackage p\n", "1:7: Missed string: \nFGH"},
		{"block on its own lines", "/*\nABCDE\nFGH\n*/\n\npackage p\n", ""},
		{"block, mismatch on the first line", "/*\nABCxE\nFGH\n*/\n\npackage p\n", "2:2: Actual: xE\nExpected:DE"},
		{"block, mismatch on the second line", "/*\nABCDE\nFGx\n*/\n\npackage p\n", "2:4: Actual: x\nExpected:H"},
		{"block after blank lines, the position ignores them", "\n\n/*\nABCxE\nFGH\n*/\n\npackage p\n", "3:3: Actual: xE\nExpected:DE"},
		{"line comment after blank lines", "\n\n// ABxDE\n// FGH\n\npackage p\n", "3:4: Actual: xDE\nExpected:CDE"},
		{"line comment, second line", "// ABCDE\n//FGx\n\npackage p\n", "2:6: Actual: x\nExpected:H"},
		{"longer header", "// ABCDE\n// FGH\n// J\n\npackage p\n", "2:7: Unexpected string: \nJ"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := check(t, two, c.src); got != c.want {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestPlaceholders(t *testing.T) {
	o := fileheader.Options{
		Template: "{{ R1 }}|{{ c2 }}|end",
		Values: fileheader.Values{
			Const:  map[string]string{"name": "a.b", "C2": "x{{ NAME }}y"},
			Regexp: map[string]string{"R0": "[0-9]+", "r1": "<{{ NAME }}>{{ R0 }}"},
		},
	}
	for _, c := range []struct{ name, src, want string }{
		{"match", "// <a.b>12|xa.by|end\n\npackage p\n", ""},
		{"a value inside a regexp is not quoted", "// <aXb>12|xa.by|end\n\npackage p\n", ""},
		{"a const is literal", "// <a.b>12|xaXby|end\n\npackage p\n", "1:12: Expected:xa.by, Actual: xaXby|end"},
		{"the regexp is searched, not anchored", "// zz<a.b>12|xa.by|end\n\npackage p\n", ""},
		{"no match names the expanded pattern", "// <a.b>|xa.by|end\n\npackage p\n", "1:4: Pattern <a.b>[0-9]+ doesn't match."},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := check(t, o, c.src); got != c.want {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestBlankLineRunsCollapse(t *testing.T) {
	o := fileheader.Options{Template: "A\n\nB"}
	if got := check(t, o, "// A\n//\n//\n// B\n\npackage p\n"); got != "" {
		t.Fatal(got)
	}
}

func TestUnknownPlaceholdersMatchTheRest(t *testing.T) {
	for _, c := range []struct{ name, tmpl, src, want string }{
		{"unknown name", "A {{ X }} end\nB", "// A zz\n// whatever\n\npackage p\n", ""},
		{"unclosed", "A {{YEAR open\nB", "// A zz\n// whatever\n\npackage p\n", ""},
		{"empty name", "A {{ }} B\nC", "// A x B\n// zz\n\npackage p\n", ""},
		{"a mismatch before it still fails", "A {{ X }}", "// B\n\npackage p\n", "1:4: Actual: B\nExpected:A {{ X }}"},
		{"a header that ends before it", "A{{ X }}", "// A\n\npackage p\n", "1:5: Missed string: {{ X }}"},
		{"a single closing brace ends the name", "A }} {{ YEAR }\nC", "// A }} " + fmt.Sprint(thisYear()) + "\n// zz\n\npackage p\n", "1:13: Actual: \nExpected:C"},
	} {
		t.Run(c.name, func(t *testing.T) {
			o := fileheader.Options{Template: c.tmpl}
			if got := check(t, o, c.src); got != c.want {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestBuiltinValues(t *testing.T) {
	rule := func(tmpl string) fileheader.Options { return fileheader.Options{Template: tmpl} }
	year := fmt.Sprint(thisYear())
	for _, c := range []struct{ name, tmpl, src, want string }{
		{"year", "{{ yEaR }}", "// " + year + "\n\npackage p\n", ""},
		{"year mismatch", "A {{ YEAR }}", "// A 1999\n\npackage p\n", "1:6: Expected:" + year + ", Actual: 1999"},
		{"range accepts a span", "{{ YEAR-RANGE }}", "// 1999-" + year + "\n\npackage p\n", ""},
		{"range names the pattern", "{{ year-range }}", "// 1999\n\npackage p\n", `1:4: Pattern ((20\d\d\-` + year + `)|(` + year + `)) doesn't match.`},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := check(t, rule(c.tmpl), c.src); got != c.want {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestUserValuesOutrankTheYearBuiltins(t *testing.T) {
	o := fileheader.Options{
		Template: "{{ YEAR }} {{ YEAR-RANGE }}",
		Values:   fileheader.Values{Const: map[string]string{"YEAR": "1999"}, Regexp: map[string]string{"year-range": "q+"}},
	}
	if got := check(t, o, "// 1999 qq\n\npackage p\n"); got != "" {
		t.Fatal(got)
	}
}

func TestRegexpBeatsConstOfTheSameName(t *testing.T) {
	o := fileheader.Options{Template: "{{ V }}", Values: fileheader.Values{Const: map[string]string{"V": "a+"}, Regexp: map[string]string{"V": "b+"}}}
	if got := check(t, o, "// bb\n\npackage p\n"); got != "" {
		t.Fatal(got)
	}
	if got := check(t, o, "// a+\n\npackage p\n"); got != "1:4: Pattern b+ doesn't match." {
		t.Fatal(got)
	}
}

func TestConfigurationErrors(t *testing.T) {
	for _, c := range []struct {
		name string
		o    fileheader.Options
		want string
	}{
		{"invalid regexp the template uses", fileheader.Options{Template: "{{ R }}", Values: fileheader.Values{Regexp: map[string]string{"R": "[a-z"}}}, "value R: error parsing regexp"},
		{"cycle", fileheader.Options{Template: "{{ A }}", Values: fileheader.Values{Const: map[string]string{"A": "{{ B }}", "B": "{{ A }}"}}}, "values refer to themselves: A -> B -> A"},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := fileheader.Rule{}.Configure(c.o)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err %v, want %q", err, c.want)
			}
		})
	}
	unused := fileheader.Options{Template: "A", Values: fileheader.Values{Regexp: map[string]string{"R": "[a-z"}, Const: map[string]string{"C": "{{ C }}"}}}
	if _, err := (fileheader.Rule{}).Configure(unused); err != nil {
		t.Fatalf("a value the template does not use is not read: %v", err)
	}
}

func TestNoTemplateReportsNothing(t *testing.T) {
	if got := check(t, fileheader.Options{}, "package p\n"); got != "" {
		t.Fatal(got)
	}
}

func TestFixtures(t *testing.T) {
	o := fileheader.Options{Template: "Copyright ACME\nSPDX-License-Identifier: MIT"}
	for file, want := range map[string]int{"headless.go": 1, "headed.go": 0} {
		src, err := os.ReadFile(filepath.Join("testdata/src/example.com/m", file))
		if err != nil {
			t.Fatal(err)
		}
		got := check(t, o, string(src))
		if n := strings.Count(got, "\n") + btoi(got != ""); n != want {
			t.Errorf("%s: %q, want %d findings", file, got, want)
		}
		if lines := strings.Count(string(src), "// want"); (want > 0) != (lines > 0) {
			t.Errorf("%s: %d want lines for %d findings", file, lines, want)
		}
	}
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

func TestYearOptionFixesTheYear(t *testing.T) {
	o := fileheader.Options{Template: "{{ YEAR }} {{ YEAR-RANGE }}", Year: 2031}
	if got := check(t, o, "// 2031 2024-2031\n\npackage p\n"); got != "" {
		t.Fatal(got)
	}
	if got, want := check(t, o, "// 2026 2031\n\npackage p\n"), "1:4: Expected:2031, Actual: 2026 2031"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestUnknownValuesAsGolangciLint(t *testing.T) {
	values := func(c map[string]string, r map[string]string) fileheader.Values {
		return fileheader.Values{Const: c, Regexp: r}
	}
	for _, c := range []struct {
		name string
		o    fileheader.Options
		src  string
		want string
	}{
		{"unknown placeholder", fileheader.Options{Template: "MY {{title}}"}, "/*MY TITLE.*/\npackage p\n", "1:1: Template has unknown value: title"},
		{"unknown placeholder under a line comment", fileheader.Options{Template: "MY {{title}}"}, "// MY TITLE.\npackage p\n", ""},
		{"unknown placeholder at file start", fileheader.Options{Template: "MY {{title}}"}, "\n\n/*MY TITLE.*/\npackage p\n", "1:1: Template has unknown value: title"},
		{"empty placeholder", fileheader.Options{Template: "A {{ }} B"}, "/*A x B*/\npackage p\n", "1:1: Template has unknown value:"},
		{"unclosed placeholder", fileheader.Options{Template: "A {{YEAR open"}, "/*A zz*/\npackage p\n", "1:1: Template has unknown value: year open"},
		{"mismatch before the placeholder", fileheader.Options{Template: "AB {{title}}"}, "/*AC*/\npackage p\n", "1:3: Actual: C\nExpected:B {{title}}"},
		{"value naming an unknown value", fileheader.Options{Template: "A", Values: values(map[string]string{"c": "x {{ nope }}"}, nil)}, "/*A*/\npackage p\n", "1:1: unknown value name nope"},
		{"nested unknown value", fileheader.Options{Template: "{{b}}", Values: values(map[string]string{"b": "x {{ c }}", "c": "{{ Missing }}"}, nil)}, "/*x*/\npackage p\n", "1:1: unknown value name missing"},
		{"value with no ending", fileheader.Options{Template: "A", Values: values(nil, map[string]string{"c": "x {{ nope"})}, "/*A*/\npackage p\n", "1:1: missed value ending"},
		{"value error with no header", fileheader.Options{Template: "A", Values: values(map[string]string{"c": "{{ nope }}"}, nil)}, "package p\n", "1:1: unknown value name nope"},
		{"value error under a line comment", fileheader.Options{Template: "A", Values: values(map[string]string{"c": "{{ nope }}"}, nil)}, "// A\npackage p\n", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := check(t, c.o, c.src); got != c.want {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}
}
