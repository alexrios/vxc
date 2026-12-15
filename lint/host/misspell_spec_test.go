package host_test

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/host"
)

func runMisspellOnSource(t *testing.T, settings map[string]any, src string) ([]string, error) {
	t.Helper()
	i := slices.IndexFunc(host.Linters, func(l host.Linter) bool { return l.Name == "misspell" })
	a, err := host.Linters[i].Configure(settings)
	if err != nil {
		return nil, err
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "a.go")
	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, src, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	conf := types.Config{Importer: importer.Default()}
	info := &types.Info{}
	pkg, err := conf.Check("p", fset, []*ast.File{f}, info)
	if err != nil {
		t.Fatal(err)
	}
	var msgs []string
	pass := &analysis.Pass{
		Analyzer:  a,
		Fset:      fset,
		Files:     []*ast.File{f},
		Pkg:       pkg,
		TypesInfo: info,
		Report: func(d analysis.Diagnostic) {
			msgs = append(msgs, d.Message)
		},
	}
	if _, err := a.Run(pass); err != nil {
		t.Fatal(err)
	}
	return msgs, nil
}

func TestMisspellSpecExamples(t *testing.T) {
	const typoThe = "te" + "h"
	const diagThe = "`" + typoThe + "` is a misspelling of `the`"

	cases := []struct {
		name     string
		settings map[string]any
		src      string
		want     []string
		wantErr  string
	}{
		{
			name:     "default neutral locale",
			settings: map[string]any{},
			src:      "package p\n// " + typoThe + " cancelled color\n",
			want:     []string{diagThe},
		},
		{
			name:     "US locale uppercase",
			settings: map[string]any{"locale": "US"},
			src:      "package p\n// " + typoThe + " cancelled color\n",
			want:     []string{diagThe, "`cancelled` is a misspelling of `canceled`"},
		},
		{
			name:     "US locale lowercase",
			settings: map[string]any{"locale": "us"},
			src:      "package p\n// " + typoThe + " cancelled color\n",
			want:     []string{diagThe, "`cancelled` is a misspelling of `canceled`"},
		},
		{
			name:     "UK locale",
			settings: map[string]any{"locale": "UK"},
			src:      "package p\n// canceled color\n",
			want:     []string{"`color` is a misspelling of `colour`"},
		},
		{
			name:     "GB locale lowercase",
			settings: map[string]any{"locale": "gb"},
			src:      "package p\n// canceled color\n",
			want:     []string{"`color` is a misspelling of `colour`"},
		},
		{
			name:     "unknown accepted locale ZZ",
			settings: map[string]any{"locale": "ZZ"},
			src:      "package p\n// " + typoThe + " cancelled color\n",
			want:     []string{diagThe},
		},
		{
			name:     "rejected locale NZ",
			settings: map[string]any{"locale": "NZ"},
			wantErr:  `misspell settings: unknown locale: "NZ"`,
		},
		{
			name:     "rejected locale au preserves case",
			settings: map[string]any{"locale": "au"},
			wantErr:  `misspell settings: unknown locale: "au"`,
		},
		{
			name:     "rejected locale CA",
			settings: map[string]any{"locale": "CA"},
			wantErr:  `misspell settings: unknown locale: "CA"`,
		},
		{
			name:     "default mode checks comments and strings",
			settings: map[string]any{"mode": "default"},
			src:      "package p\n// " + typoThe + "\nvar s = \"" + typoThe + "\"\n",
			want:     []string{diagThe, diagThe},
		},
		{
			name:     "restricted mode checks comments only",
			settings: map[string]any{"mode": "RESTRICTED"},
			src:      "package p\n// " + typoThe + "\nvar s = \"" + typoThe + "\"\n",
			want:     []string{diagThe},
		},
		{
			name: "unicode extra word accepted",
			settings: map[string]any{
				"extra-words": []any{map[string]any{"typo": "café", "correction": "coffee"}},
			},
			src:  "package p\n// clean\n",
			want: nil,
		},
		{
			name: "extra word normalized to lowercase",
			settings: map[string]any{
				"extra-words": []any{map[string]any{"typo": "CustomTypo", "correction": "CustomFix"}},
			},
			src:  "package p\n// customtypo\n",
			want: []string{"`customtypo` is a misspelling of `customfix`"},
		},
		{
			name: "ignore-rules removes built-in and extra words",
			settings: map[string]any{
				"extra-words":  []any{map[string]any{"typo": "customtypo", "correction": "customfix"}},
				"ignore-rules": []any{typoThe, "customtypo"},
			},
			src:  "package p\n// " + typoThe + " customtypo\n",
			want: nil,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := runMisspellOnSource(t, tc.settings, tc.src)
			if tc.wantErr != "" {
				if err == nil || err.Error() != tc.wantErr {
					t.Fatalf("err = %v, want %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected err: %v", err)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestMisspellUsesPassReaderWithPhysicalFilename(t *testing.T) {
	const typo = "te" + "h"
	const source = "package p\n//line virtual.go:30\n// " + typo + "\n"
	name := filepath.Join(t.TempDir(), "buffer.go")
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, name, source, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(host.Linters, func(l host.Linter) bool { return l.Name == "misspell" })
	a, err := host.Linters[i].Configure(nil)
	if err != nil {
		t.Fatal(err)
	}
	var diagnostics []analysis.Diagnostic
	pass := &analysis.Pass{
		Analyzer: a,
		Fset:     fset,
		Files:    []*ast.File{f},
		ReadFile: func(filename string) ([]byte, error) {
			if filename != name {
				t.Fatalf("read %q, want physical filename %q", filename, name)
			}
			return []byte(source), nil
		},
		Report: func(d analysis.Diagnostic) { diagnostics = append(diagnostics, d) },
	}
	if _, err := a.Run(pass); err != nil {
		t.Fatal(err)
	}
	start := fset.File(f.FileStart).LineStart(3) + 3
	end := start + token.Pos(len(typo))
	if len(diagnostics) != 1 || diagnostics[0].Pos != start || diagnostics[0].End != end {
		t.Fatalf("got diagnostics %+v, want one at [%d, %d)", diagnostics, start, end)
	}
	if len(diagnostics[0].SuggestedFixes) != 1 || len(diagnostics[0].SuggestedFixes[0].TextEdits) != 1 {
		t.Fatalf("got SuggestedFixes %+v, want one fix with one edit", diagnostics[0].SuggestedFixes)
	}
	ed := diagnostics[0].SuggestedFixes[0].TextEdits[0]
	if ed.Pos != start || ed.End != end || string(ed.NewText) != "the" {
		t.Fatalf("got TextEdit %+v, want [%d, %d) -> %q", ed, start, end, "the")
	}
}
