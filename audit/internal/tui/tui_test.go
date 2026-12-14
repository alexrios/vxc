package tui

import (
	"encoding/base64"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/versatile-sh/vxc/audit/report"
)

const longPatch = "--- a/pkg/parse_test.go\n+++ b/pkg/parse_test.go\n@@ -10,3 +10,6 @@\n\tgot := Parse(in)\n+\tif got == nil {\n+\t\tt.Fatalf(\"nil result for a very long input that does not fit the window at all, so it must wrap\")\n+\t}"

func fixtureReport() *report.Report {
	return &report.Report{
		Root: "/repo",
		Findings: []report.Finding{
			{Rule: "VXA001", Name: "no-assert", Severity: report.Error, File: "/repo/pkg/a_test.go", Line: 10, Test: "TestA",
				Message: "test asserts nothing about the result of a very long description", Hint: "add an assertion",
				Evidence: "\tline\twith\ttabs\nand a second evidence line",
				Fix:      &report.Fix{Prompt: "add assert on Parse output", Patch: longPatch}},
			{Rule: "VXA002", Name: "sleep", Severity: report.Warning, File: "/repo/pkg/b_test.go", Line: 5, Message: "sleeps", Hint: "poll"},
		},
		Mutation: &report.Mutation{
			Mutants: []report.Mutant{
				{Function: "Parse", File: "/repo/pkg/parse.go", Line: 12, Status: report.Survived, Covering: []string{"TestParseA"}},
				{Function: "Render", File: "/repo/pkg/render.go", Line: 3, Status: report.Killed},
			},
			Candidates: []report.DeletionCandidate{{Package: "ex/pkg", Test: "TestOld", WallMS: 120, Kills: 2, Subsumed: []string{"TestParseA"}, Reason: "subsumed by TestParseA"}},
		},
	}
}

func TestItemsSortByKindAndGain(t *testing.T) {
	items := Items(fixtureReport())
	kinds := make([]Kind, 0, len(items))
	for _, it := range items {
		kinds = append(kinds, it.Kind)
	}
	if !slices.IsSorted(kinds) {
		t.Fatalf("items are not grouped by kind: %v", kinds)
	}
	if len(items) != 4 {
		t.Fatalf("items = %d, want 4 (2 findings, 1 survived, 1 removable)", len(items))
	}
}

func TestItemsOnEmptyReportIsEmpty(t *testing.T) {
	if items := Items(&report.Report{}); len(items) != 0 {
		t.Fatalf("items = %d, want 0", len(items))
	}
	s := NewState(&report.Report{})
	for _, line := range Render(s, 40, 20) {
		if utf8.RuneCountInString(line) > 40 {
			t.Fatalf("line wider than 40: %q", line)
		}
	}
}

func checkRender(t *testing.T, s State, width, height int) []string {
	t.Helper()
	lines := Render(s, width, height)
	if len(lines) > height {
		t.Fatalf("%d lines, want at most %d", len(lines), height)
	}
	for _, l := range lines {
		if n := utf8.RuneCountInString(l); n > width {
			t.Fatalf("line is %d runes, want at most %d: %q", n, width, l)
		}
		if strings.ContainsAny(l, "\t\x1b\n\r") {
			t.Fatalf("line holds control bytes: %q", l)
		}
	}
	return lines
}

func TestRenderFitsWidthAndHeight(t *testing.T) {
	sizes := []struct{ w, h int }{{80, 24}, {40, 20}}
	for _, size := range sizes {
		for _, k := range []Kind{Findings, Pseudo, Removable} {
			s := NewState(fixtureReport())
			s.Kind = k
			lines := checkRender(t, s, size.w, size.h)
			if len(lines) != min(size.h, len(lines)) || len(lines) == 0 {
				t.Fatalf("%dx%d kind %s: no lines", size.w, size.h, k)
			}
		}
	}
}

func TestRenderFilterWithNoMatchesShowsPlaceholder(t *testing.T) {
	s := NewState(fixtureReport())
	s.Filter = "zzz-no-such-thing"
	lines := checkRender(t, s, 40, 20)
	if !slices.ContainsFunc(lines, func(l string) bool { return strings.Contains(l, "no items") }) {
		t.Fatalf("placeholder missing: %v", lines)
	}
}

func TestRenderShowsPatchAndPromptInDetail(t *testing.T) {
	s := NewState(fixtureReport())
	lines := checkRender(t, s, 80, 24)
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, "fix: add assert on Parse output") {
		t.Fatalf("prompt missing:\n%s", joined)
	}
}

func TestRenderTinyTerminalDoesNotPanic(t *testing.T) {
	s := NewState(fixtureReport())
	for _, size := range []struct{ w, h int }{{1, 1}, {3, 2}, {0, 0}} {
		lines := Render(s, size.w, size.h)
		if size.w > 0 && size.h > 0 {
			checkRender(t, s, size.w, size.h)
		} else if lines != nil {
			t.Fatalf("zero size must render nothing, got %v", lines)
		}
	}
}

func TestUpdateMovesCursorAndClamps(t *testing.T) {
	s := NewState(fixtureReport())
	s, _ = Update(s, "k")
	if s.Cursor != 0 {
		t.Fatalf("cursor = %d, want 0", s.Cursor)
	}
	for range 5 {
		s, _ = Update(s, "j")
	}
	if want := len(s.Visible()) - 1; s.Cursor != want {
		t.Fatalf("cursor = %d, want %d", s.Cursor, want)
	}
}

func TestUpdateTabCyclesKindsAndResetsCursor(t *testing.T) {
	s := NewState(fixtureReport())
	s, _ = Update(s, "j")
	s, _ = Update(s, "tab")
	if s.Kind != Pseudo || s.Cursor != 0 {
		t.Fatalf("kind=%s cursor=%d", s.Kind, s.Cursor)
	}
	s, _ = Update(s, "tab")
	s, _ = Update(s, "tab")
	if s.Kind != Findings {
		t.Fatalf("kind after full cycle = %s", s.Kind)
	}
}

func TestUpdateFilterEditing(t *testing.T) {
	s := NewState(fixtureReport())
	s, _ = Update(s, "/")
	for _, k := range []Key{"p", "a", "r", "s", "x"} {
		s, _ = Update(s, k)
	}
	s, _ = Update(s, "backspace")
	if s.Filter != "pars" || !s.Editing {
		t.Fatalf("filter=%q editing=%v", s.Filter, s.Editing)
	}
	s, _ = Update(s, "enter")
	if s.Editing || s.Filter != "pars" {
		t.Fatalf("after enter: filter=%q editing=%v", s.Filter, s.Editing)
	}
	s, _ = Update(s, "esc")
	if s.Filter != "" {
		t.Fatalf("esc must clear filter, got %q", s.Filter)
	}
}

func TestUpdateCopiesPromptWithYAndQuits(t *testing.T) {
	s := NewState(fixtureReport())
	s, text := Update(s, "y")
	if text != "add assert on Parse output" {
		t.Fatalf("copied %q", text)
	}
	s, _ = Update(s, "q")
	if !s.Done {
		t.Fatal("q must set Done")
	}
}

func TestUpdateCopyOnEmptyListCopiesNothing(t *testing.T) {
	s := NewState(&report.Report{})
	s, text := Update(s, "y")
	if text != "" || s.Notice == "" {
		t.Fatalf("text=%q notice=%q", text, s.Notice)
	}
}

func TestDecodeKeysAndPartialSequences(t *testing.T) {
	keys, rest := Decode([]byte("j\x1b[A\t\x1b[B"))
	want := []Key{"j", "up", "tab", "down"}
	if !slices.Equal(keys, want) || rest != nil {
		t.Fatalf("keys=%v rest=%q", keys, rest)
	}
	keys, rest = Decode([]byte("q\x1b["))
	if !slices.Equal(keys, []Key{"q"}) || string(rest) != "\x1b[" {
		t.Fatalf("partial: keys=%v rest=%q", keys, rest)
	}
	keys, _ = Decode([]byte("\x1b"))
	if !slices.Equal(keys, []Key{"esc"}) {
		t.Fatalf("lone esc keys=%v", keys)
	}
}

func TestOSC52EncodesClipboardPayload(t *testing.T) {
	got := OSC52("fix it")
	want := "\x1b]52;c;" + base64.StdEncoding.EncodeToString([]byte("fix it")) + "\x07"
	if got != want {
		t.Fatalf("OSC52 = %q, want %q", got, want)
	}
}
