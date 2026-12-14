package gomoddirectives

import (
	"regexp"
	"slices"
	"strconv"
	"testing"

	upstream "github.com/ldez/gomoddirectives"
	"golang.org/x/mod/modfile"

	"github.com/versatile-sh/vxc/lint/typedapi"
)

var modules = map[string]string{
	"plain": "module example.com/app\n\ngo 1.24\n",
	"all": `module example.com/app

go 1.23.1

toolchain go1.22.0

tool golang.org/x/tools/cmd/stringer

godebug default=go1.21

exclude example.com/bad v1.0.0

ignore vendor/x

ignore .hidden/y

ignore _under

ignore testdata

replace example.com/a => example.com/a v1.2.3

replace example.com/b => ../local

replace example.com/a => example.com/a v1.2.4

replace example.com/same v1.0.0 => example.com/same v1.0.0

replace example.com/c v1.0.0 => example.com/c v2.0.0

retract v1.0.0

retract (
	v1.0.1 // reason
	v1.0.2
)
`,
	"gowrong":   "module example.com/app\n\ngo 1.18\n",
	"toolchain": "module example.com/app\n\ngo 1.24\n\ntoolchain go1.24.0\n",
	"badpath":   "module Example.com/App\n\ngo 1.24\n",
	"empty":     "module example.com/app\n",
	"allowed":   "module example.com/app\n\ngo 1.24\n\nreplace example.com/a => example.com/a v1.0.0\nreplace example.com/b => ./b\n",
}

var optionSets = map[string]typedapi.GomoddirectivesSettings{
	"default": {},
	"strict": {
		ExcludeForbidden: true, IgnoreForbidden: true, ToolchainForbidden: true, ToolForbidden: true,
		GoDebugForbidden: true, CheckModulePath: true, RetractAllowNoExplanation: false,
	},
	"allow": {
		ReplaceAllowList: []string{"example.com/a"}, ReplaceLocal: true, RetractAllowNoExplanation: true,
	},
	"patterns": {
		ToolchainPattern: `^go1\.2[0-3]`, GoVersionPattern: `^1\.2[0-9]`,
	},
	"replace-all": {ReplaceAllowAll: true, ReplaceLocal: true},
}

func TestNativeMatchesUpstreamOnGoModFiles(t *testing.T) {
	compared := 0
	for name, src := range modules {
		f, err := modfile.Parse("go.mod", []byte(src), nil)
		if err != nil {
			t.Fatalf("%s: parse: %v", name, err)
		}
		for oname, s := range optionSets {
			got := nativeResults(t, f, s)
			want := upstreamResults(t, f, s)
			if !slices.Equal(got, want) {
				t.Errorf("%s/%s:\n native   %v\n upstream %v", name, oname, got, want)
			}
			compared += len(want)
		}
	}
	if compared == 0 {
		t.Fatal("upstream reported no findings: the comparison proves nothing")
	}
}

func TestNativeFindsTheForbiddenDirectives(t *testing.T) {
	f, err := modfile.Parse("go.mod", []byte(modules["all"]), nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(nativeResults(t, f, optionSets["strict"])); got < 10 {
		t.Fatalf("strict settings reported %d findings, want at least 10", got)
	}
}

func nativeResults(t *testing.T, f *modfile.File, s typedapi.GomoddirectivesSettings) []string {
	t.Helper()
	if _, err := New(s); err != nil {
		t.Fatal(err)
	}
	opts := options{
		replaceAllowAll: s.ReplaceAllowAll, replaceAllowList: s.ReplaceAllowList, replaceAllowLocal: s.ReplaceLocal,
		excludeForbidden: s.ExcludeForbidden, ignoreForbidden: s.IgnoreForbidden,
		retractAllowNoExplanation: s.RetractAllowNoExplanation, toolchainForbidden: s.ToolchainForbidden,
		toolForbidden: s.ToolForbidden, goDebugForbidden: s.GoDebugForbidden, checkModulePath: s.CheckModulePath,
		toolchainPattern: compile(s.ToolchainPattern), goVersionPattern: compile(s.GoVersionPattern),
	}
	var out []string
	for _, r := range analyzeFile(f, opts) {
		out = append(out, format(r.reason, r.start.Line, r.start.Column))
	}
	return out
}

func upstreamResults(t *testing.T, f *modfile.File, s typedapi.GomoddirectivesSettings) []string {
	t.Helper()
	opts := upstream.Options{
		ReplaceAllowAll: s.ReplaceAllowAll, ReplaceAllowList: s.ReplaceAllowList, ReplaceAllowLocal: s.ReplaceLocal,
		ExcludeForbidden: s.ExcludeForbidden, IgnoreForbidden: s.IgnoreForbidden,
		RetractAllowNoExplanation: s.RetractAllowNoExplanation, ToolchainForbidden: s.ToolchainForbidden,
		ToolForbidden: s.ToolForbidden, GoDebugForbidden: s.GoDebugForbidden, CheckModulePath: s.CheckModulePath,
		ToolchainPattern: compile(s.ToolchainPattern), GoVersionPattern: compile(s.GoVersionPattern),
	}
	var out []string
	for _, r := range upstream.AnalyzeFile(f, opts) {
		out = append(out, format(r.Reason, r.Start.Line, r.Start.Column))
	}
	return out
}

func compile(expr string) *regexp.Regexp {
	if expr == "" {
		return nil
	}
	return regexp.MustCompile(expr)
}

func format(reason string, line, col int) string {
	return reason + " @" + strconv.Itoa(line) + ":" + strconv.Itoa(col)
}
