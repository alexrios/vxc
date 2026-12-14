package gen

import (
	"fmt"
	"go/format"
	"strings"
)

const tableEnd = "\t}\n\tfor _, tc := range tests {"

type testCase struct {
	args []string
	want []string
}

func caseLine(index int, p *fnPlan, c testCase) string {
	parts := []string{fmt.Sprintf("name: %q", fmt.Sprintf("vx_%d", index))}
	for i, s := range p.slots {
		parts = append(parts, s.field+": "+c.args[i])
	}
	for i, w := range c.want {
		parts = append(parts, fmt.Sprintf("want%d: %s", i, w))
	}
	return "\t\t{" + strings.Join(parts, ", ") + "},\n"
}

func testFunc(p *fnPlan, cases []testCase) string {
	var b strings.Builder
	fmt.Fprintf(&b, "func %s(t *testing.T) {\n\ttests := []struct {\n\t\tname string\n", p.testName)
	for _, s := range p.slots {
		fmt.Fprintf(&b, "\t\t%s %s\n", s.field, s.text)
	}
	for i, r := range p.results {
		fmt.Fprintf(&b, "\t\twant%d %s\n", i, r)
	}
	b.WriteString("\t}{\n")
	for i, c := range cases {
		b.WriteString(caseLine(i+1, p, c))
	}
	b.WriteString(tableEnd + "\n\t\tt.Run(tc.name, func(t *testing.T) {\n")
	b.WriteString("\t\t\t" + gotNames(p) + " := " + callText(p) + "\n")
	for i := range p.results {
		fmt.Fprintf(&b, "\t\t\tif !reflect.DeepEqual(got%d, tc.want%d) {\n\t\t\t\tt.Errorf(\"result %d = %%#v, want %%#v\", got%d, tc.want%d)\n\t\t\t}\n", i, i, i, i, i)
	}
	b.WriteString("\t\t})\n\t}\n}\n")
	return b.String()
}

func gotNames(p *fnPlan) string {
	names := make([]string, len(p.results))
	for i := range names {
		names[i] = fmt.Sprintf("got%d", i)
	}
	return strings.Join(names, ", ")
}

func callText(p *fnPlan) string {
	args := make([]string, 0, len(p.slots))
	for _, s := range p.slots {
		if s.field != "recv" {
			args = append(args, "tc."+s.field)
		}
	}
	return p.call + "(" + strings.Join(args, ", ") + ")"
}

func newTestFile(pkgName string, p *fnPlan, cases []testCase) ([]byte, error) {
	src := "package " + pkgName + "\n\nimport (\n\t\"reflect\"\n\t\"testing\"\n)\n\n" + testFunc(p, cases)
	return format.Source([]byte(src))
}

func extendTestFile(existing []byte, pkgName string, p *fnPlan, cases []testCase) ([]byte, error) {
	text := string(existing)
	header := "func " + p.testName + "(t *testing.T) {"
	start := strings.Index(text, header)
	if start < 0 {
		return appendTest(text, pkgName, p, cases)
	}
	end := strings.Index(text[start:], tableEnd)
	if end < 0 {
		return nil, fmt.Errorf("%s has no generated table to extend", p.testName)
	}
	at := start + end
	next := strings.Count(text[start:at], "name: \"vx_") + 1
	var added strings.Builder
	for i, c := range cases {
		added.WriteString(caseLine(next+i, p, c))
	}
	return format.Source([]byte(text[:at] + added.String() + text[at:]))
}

func appendTest(text, pkgName string, p *fnPlan, cases []testCase) ([]byte, error) {
	if !strings.Contains(text, "package "+pkgName) {
		return nil, fmt.Errorf("existing test file is not in package %s", pkgName)
	}
	return format.Source([]byte(text + "\n" + testFunc(p, cases)))
}
