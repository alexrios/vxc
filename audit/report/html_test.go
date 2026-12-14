package report

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func renderHTML(t *testing.T, r *Report, detail string) string {
	t.Helper()
	var buf bytes.Buffer
	if err := WriteHTML(&buf, r, RenderOptions{Detail: detail}); err != nil {
		t.Fatalf("WriteHTML: %v", err)
	}
	return buf.String()
}

func TestWriteHTMLSelfContained(t *testing.T) {
	got := renderHTML(t, fixture(), DetailNormal)
	if !strings.HasPrefix(got, "<!DOCTYPE html>") || !strings.HasSuffix(got, "</html>\n") {
		t.Errorf("not a whole HTML document")
	}
	for _, banned := range []string{"<script", "http://", "https://", "<link", "<img", "src=", "href="} {
		if strings.Contains(got, banned) {
			t.Errorf("output contains %q, want no external or script content", banned)
		}
	}
}

func TestWriteHTMLNormalSections(t *testing.T) {
	got := renderHTML(t, fixture(), DetailNormal)
	for _, want := range []string{
		"<h2>Summary</h2>",
		"<h2>Packages</h2>",
		"<td>pkg</td><td>2</td><td>1</td><td>1</td><td>2</td>",
		"<h2>Findings</h2>",
		"VXA001",
		"<h2>Survived mutants</h2>",
		"<td>Parse</td>",
		"TestParseA, TestParseB",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("normal output lacks %q", want)
		}
	}
	if strings.Contains(got, "Killed mutants") {
		t.Errorf("normal output lists killed mutants")
	}
}

func TestWriteHTMLFullListsKilled(t *testing.T) {
	got := renderHTML(t, fixture(), DetailFull)
	if !strings.Contains(got, "<h2>Killed mutants</h2>") || !strings.Contains(got, "<td>Render</td>") {
		t.Errorf("full output lacks the killed Render mutant")
	}
}

func TestWriteHTMLSummaryOnlyScore(t *testing.T) {
	got := renderHTML(t, fixture(), DetailSummary)
	if !strings.Contains(got, "<td>50.0%</td>") {
		t.Errorf("summary lacks the score")
	}
	for _, absent := range []string{"<h2>Packages</h2>", "<h2>Findings</h2>", "<h2>Survived mutants</h2>"} {
		if strings.Contains(got, absent) {
			t.Errorf("summary contains %q", absent)
		}
	}
}

func TestWriteHTMLEscapes(t *testing.T) {
	r := fixture()
	r.Findings[0].Message = `<script>alert(1)</script>`
	got := renderHTML(t, r, DetailNormal)
	if strings.Contains(got, "<script>alert") || !strings.Contains(got, "&lt;script&gt;alert(1)") {
		t.Errorf("finding message not escaped")
	}
}

func TestWriteHTMLSourceContext(t *testing.T) {
	dir := t.TempDir()
	var src strings.Builder
	for i := 1; i <= 20; i++ {
		fmt.Fprintf(&src, "line %d\n", i)
	}
	file := filepath.Join(dir, "parse.go")
	if err := os.WriteFile(file, []byte(src.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	r := fixture()
	r.Root = dir
	r.Mutation.Mutants[0].File = file
	r.Mutation.Mutants[0].Line = 10
	got := renderHTML(t, r, DetailNormal)
	for _, want := range []string{"line 8", "line 9", "&gt;    10  line 10", "line 11", "line 12"} {
		if !strings.Contains(got, want) {
			t.Errorf("context lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "line 7") || strings.Contains(got, "line 13") {
		t.Errorf("context wider than two lines around line 10")
	}
}

func TestWriteHTMLScalesTo10kMutants(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "big.go")
	if err := os.WriteFile(file, []byte(strings.Repeat("func f() int { return 1 }\n", 400)), 0o600); err != nil {
		t.Fatal(err)
	}
	r := fixture()
	r.Root = dir
	r.Findings = nil
	r.Mutation.Mutants = nil
	for i := 0; i < 10000; i++ {
		st := Survived
		if i%2 == 0 {
			st = Killed
		}
		r.Mutation.Mutants = append(r.Mutation.Mutants, Mutant{
			ID: i, Function: fmt.Sprintf("F%d", i), File: file, Line: 1 + i%400,
			Status: st, Covering: []string{"TestBig"}, KilledBy: []string{"TestBig"},
		})
	}
	r.Summarize()
	normal := renderHTML(t, r, DetailNormal)
	full := renderHTML(t, r, DetailFull)
	t.Logf("10k mutants: normal %d bytes, full %d bytes", len(normal), len(full))
	if n := strings.Count(normal, "<tr><td>"); n < 5000 {
		t.Errorf("normal rows = %d, want every survivor", n)
	}
	if len(normal) > 5<<20 || len(full) > 8<<20 {
		t.Errorf("HTML too large: normal %d, full %d bytes", len(normal), len(full))
	}
}
