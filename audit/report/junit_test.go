package report

import (
	"bytes"
	"encoding/xml"
	"strings"
	"testing"
)

type junitDoc struct {
	XMLName  xml.Name `xml:"testsuites"`
	Tests    int      `xml:"tests,attr"`
	Failures int      `xml:"failures,attr"`
	Skipped  int      `xml:"skipped,attr"`
	Suites   []struct {
		Name     string `xml:"name,attr"`
		Tests    int    `xml:"tests,attr"`
		Failures int    `xml:"failures,attr"`
		Skipped  int    `xml:"skipped,attr"`
		Cases    []struct {
			Name      string `xml:"name,attr"`
			Classname string `xml:"classname,attr"`
			Failure   *struct {
				Message string `xml:"message,attr"`
				Type    string `xml:"type,attr"`
			} `xml:"failure"`
			Skipped *struct{} `xml:"skipped"`
		} `xml:"testcase"`
	} `xml:"testsuite"`
}

func renderJUnit(t *testing.T, r *Report, detail string) (string, junitDoc) {
	t.Helper()
	var buf bytes.Buffer
	if err := WriteJUnit(&buf, r, RenderOptions{Detail: detail}); err != nil {
		t.Fatalf("WriteJUnit: %v", err)
	}
	var doc junitDoc
	if err := xml.Unmarshal(buf.Bytes(), &doc); err != nil {
		t.Fatalf("output is not well-formed XML: %v\n%s", err, buf.String())
	}
	return buf.String(), doc
}

func TestWriteJUnitGoldenNormal(t *testing.T) {
	got, _ := renderJUnit(t, fixture(), DetailNormal)
	want := `<?xml version="1.0" encoding="UTF-8"?>
<testsuites name="vxaudit" tests="3" failures="3" errors="0" skipped="0" time="0.000">
  <testsuite name="pkg" tests="3" failures="3" errors="0" skipped="0" time="0.000">
    <testcase name="VXA001 pkg/a_test.go:10" classname="pkg" time="0.000">
      <failure message="test asserts nothing" type="VXA001">add an assertion</failure>
    </testcase>
    <testcase name="VXA002 pkg/b_test.go:5" classname="pkg" time="0.000">
      <failure message="sleeps for 2s" type="VXA002">poll instead</failure>
    </testcase>
    <testcase name="mutant 1 Parse pkg/parse.go:12" classname="pkg" time="0.000">
      <failure message="survived: Parse" type="survived">covered by: TestParseA, TestParseB</failure>
    </testcase>
  </testsuite>
</testsuites>
`
	if got != want {
		t.Errorf("normal JUnit differs:\n--- got\n%s\n--- want\n%s", got, want)
	}
}

func TestWriteJUnitFullAddsKilledMutants(t *testing.T) {
	_, doc := renderJUnit(t, fixture(), DetailFull)
	if doc.Tests != 4 || doc.Failures != 3 {
		t.Fatalf("full: tests=%d failures=%d, want 4 and 3", doc.Tests, doc.Failures)
	}
	var passing []string
	for _, c := range doc.Suites[0].Cases {
		if c.Failure == nil && c.Skipped == nil {
			passing = append(passing, c.Name)
		}
	}
	if len(passing) != 1 || !strings.Contains(passing[0], "Render") {
		t.Errorf("passing cases = %v, want the killed Render mutant", passing)
	}
}

func TestWriteJUnitSummaryHasNoCases(t *testing.T) {
	_, doc := renderJUnit(t, fixture(), DetailSummary)
	if doc.Tests != 0 || len(doc.Suites) != 0 {
		t.Errorf("summary: tests=%d suites=%d, want none", doc.Tests, len(doc.Suites))
	}
}

func TestWriteJUnitGroupsByPackage(t *testing.T) {
	r := fixture()
	r.Mutation.Mutants[0].Package = "example.com/x/other"
	_, doc := renderJUnit(t, r, DetailNormal)
	names := map[string]int{}
	for _, s := range doc.Suites {
		names[s.Name] = s.Tests
	}
	if names["pkg"] != 2 || names["example.com/x/other"] != 1 {
		t.Errorf("suites = %v, want pkg:2 and example.com/x/other:1", names)
	}
}

func TestWriteJUnitEscapesMarkup(t *testing.T) {
	r := fixture()
	r.Findings[0].Message = `bad <tag> & "quote"`
	got, _ := renderJUnit(t, r, DetailNormal)
	if !strings.Contains(got, "&lt;tag&gt; &amp;") {
		t.Errorf("message not escaped:\n%s", got)
	}
}
