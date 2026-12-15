package misspell

import (
	"cmp"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"testing"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typedapi"
)

func runAnalyzerOnSource(t *testing.T, s typedapi.MisspellSettings, src string) (*token.File, []analysis.Diagnostic) {
	t.Helper()
	a, err := New(s)
	if err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(t.TempDir(), "a.go")
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, name, src, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	var diags []analysis.Diagnostic
	pass := &analysis.Pass{
		Analyzer: a,
		Fset:     fset,
		Files:    []*ast.File{f},
		ReadFile: func(filename string) ([]byte, error) {
			if filename != name {
				t.Fatalf("read %q, want physical filename %q", filename, name)
			}
			return []byte(src), nil
		},
		Report: func(d analysis.Diagnostic) {
			diags = append(diags, d)
		},
	}
	if _, err := a.Run(pass); err != nil {
		t.Fatal(err)
	}
	return fset.File(f.FileStart), diags
}

func applySuggestedFixes(t *testing.T, tf *token.File, src string, diags []analysis.Diagnostic) string {
	t.Helper()
	type byteEdit struct {
		start, end int
		newText    string
	}
	fileEnd := token.Pos(tf.Base() + tf.Size())
	var edits []byteEdit
	for _, d := range diags {
		if len(d.SuggestedFixes) != 1 {
			t.Fatalf("diagnostic %q has %d SuggestedFixes, want 1", d.Message, len(d.SuggestedFixes))
		}
		fix := d.SuggestedFixes[0]
		if fix.Message == "" {
			t.Fatalf("diagnostic %q has empty SuggestedFix.Message", d.Message)
		}
		if len(fix.TextEdits) != 1 {
			t.Fatalf("diagnostic %q has %d TextEdits, want 1", d.Message, len(fix.TextEdits))
		}
		ed := fix.TextEdits[0]
		if ed.Pos != d.Pos || ed.End != d.End {
			t.Fatalf("diagnostic %q edit range [%d, %d) != diagnostic range [%d, %d)", d.Message, ed.Pos, ed.End, d.Pos, d.End)
		}
		if ed.Pos < token.Pos(tf.Base()) || ed.End > fileEnd || ed.End < ed.Pos {
			t.Fatalf("diagnostic %q edit range [%d, %d) out of file bounds [%d, %d]", d.Message, ed.Pos, ed.End, tf.Base(), fileEnd)
		}
		edits = append(edits, byteEdit{
			start:   tf.Offset(ed.Pos),
			end:     tf.Offset(ed.End),
			newText: string(ed.NewText),
		})
	}
	slices.SortFunc(edits, func(a, b byteEdit) int {
		if c := cmp.Compare(a.start, b.start); c != 0 {
			return c
		}
		return cmp.Compare(a.end, b.end)
	})
	for i := 1; i < len(edits); i++ {
		if edits[i].start < edits[i-1].end {
			t.Fatalf("overlapping edits: [%d, %d) and [%d, %d)", edits[i-1].start, edits[i-1].end, edits[i].start, edits[i].end)
		}
	}
	out := []byte(src)
	for i := len(edits) - 1; i >= 0; i-- {
		ed := edits[i]
		out = append(out[:ed.start], append([]byte(ed.newText), out[ed.end:]...)...)
	}
	return string(out)
}

func TestSuggestedFixes(t *testing.T) {
	t.Parallel()

	const (
		typoDef  = "defi" + "nately"
		typoRec  = "rec" + "ieve"
		typoRecT = "Rec" + "ieve"
		typoRecU = "REC" + "IEVE"
		typoOcc  = "occ" + "ured"
		typoSep  = "sep" + "erate"
		typoThe  = "te" + "h"
		typoAcc  = "acom" + "modate"
		typoCan  = "can" + "celled"
	)

	cases := []struct {
		name     string
		settings typedapi.MisspellSettings
		src      string
		want     string
		wantN    int
	}{
		{
			name:  "line comment",
			src:   "package p\n\n// F is " + typoDef + " wrong.\nfunc F() {}\n",
			want:  "package p\n\n// F is definitely wrong.\nfunc F() {}\n",
			wantN: 1,
		},
		{
			name:  "block comment",
			src:   "package p\n\n/*\nFirst " + typoOcc + " here.\nSecond " + typoSep + " there.\n*/\nfunc F() {}\n",
			want:  "package p\n\n/*\nFirst occurred here.\nSecond separate there.\n*/\nfunc F() {}\n",
			wantN: 2,
		},
		{
			name:  "interpreted and raw string literals",
			src:   "package p\n\nvar (\n\ta = \"" + typoRec + "\\n" + typoSep + "\"\n\tb = `" + typoAcc + " and " + typoOcc + "`\n)\n",
			want:  "package p\n\nvar (\n\ta = \"receive\\nseparate\"\n\tb = `accommodate and occurred`\n)\n",
			wantN: 4,
		},
		{
			name:  "multiple typos on the same line with case preservation",
			src:   "package p\n\n// " + typoOcc + " and " + typoSep + " and " + typoRecU + " " + typoRecT + " " + typoRec + "\nvar s = \"" + typoThe + " " + typoSep + "\"\n",
			want:  "package p\n\n// occurred and separate and RECEIVE Receive receive\nvar s = \"the separate\"\n",
			wantN: 7,
		},
		{
			name:  "utf8 characters before typo on same line",
			src:   "package p\n\n// caf\u00e9 " + typoRec + " na\u00efve " + typoThe + " 日本語 " + typoOcc + "\nvar u = \"日本語 " + typoRec + " \u2014 " + typoSep + "\"\n",
			want:  "package p\n\n// caf\u00e9 receive na\u00efve the 日本語 occurred\nvar u = \"日本語 receive \u2014 separate\"\n",
			wantN: 5,
		},
		{
			name:  "typo at EOF without trailing newline",
			src:   "package p\n// " + typoRec,
			want:  "package p\n// receive",
			wantN: 1,
		},
		{
			name:  "crlf line endings",
			src:   "package p\r\n// " + typoRec + "\r\nvar s = \"" + typoSep + "\"\r\n",
			want:  "package p\r\n// receive\r\nvar s = \"separate\"\r\n",
			wantN: 2,
		},
		{
			name:  "line directive uses physical offsets",
			src:   "package p\n//line virtual.go:30\n// caf\u00e9 " + typoThe + "\n",
			want:  "package p\n//line virtual.go:30\n// caf\u00e9 the\n",
			wantN: 1,
		},
		{
			name:     "restricted mode fixes comments only",
			settings: typedapi.MisspellSettings{Mode: "restricted"},
			src:      "package p\n// " + typoThe + "\nvar s = \"" + typoRec + "\"\n",
			want:     "package p\n// the\nvar s = \"" + typoRec + "\"\n",
			wantN:    1,
		},
		{
			name:     "US locale fixes regional spelling",
			settings: typedapi.MisspellSettings{Locale: "US"},
			src:      "package p\n// " + typoCan + "\n",
			want:     "package p\n// canceled\n",
			wantN:    1,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tf, diags := runAnalyzerOnSource(t, tc.settings, tc.src)
			if len(diags) != tc.wantN {
				t.Fatalf("got %d diagnostics (%+v), want %d", len(diags), diags, tc.wantN)
			}
			got := applySuggestedFixes(t, tf, tc.src, diags)
			if got != tc.want {
				t.Fatalf("fixed source mismatch:\ngot:\n%q\nwant:\n%q", got, tc.want)
			}
			_, after := runAnalyzerOnSource(t, tc.settings, got)
			if len(after) != 0 {
				t.Fatalf("re-running analyzer on fixed source reported %d diagnostics: %+v", len(after), after)
			}
		})
	}
}
