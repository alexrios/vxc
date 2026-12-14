package compat

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

type goldenMutation struct {
	ID        string `json:"id"`
	Type      string `json:"type"`
	Status    string `json:"status"`
	Line      int    `json:"line"`
	Column    int    `json:"column"`
	EndLine   int    `json:"end_line"`
	EndColumn int    `json:"end_column"`
}

type goldenReport struct {
	GoModule string `json:"go_module"`
	Files    []struct {
		FileName  string           `json:"file_name"`
		Mutations []goldenMutation `json:"mutations"`
	} `json:"files"`
}

func readGolden(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "gremlins", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func goldenRun(t *testing.T) *Run {
	t.Helper()
	var rep goldenReport
	if err := json.Unmarshal(readGolden(t, "g1.json"), &rep); err != nil {
		t.Fatal(err)
	}
	statuses := map[string]Status{}
	for s, name := range gremlinsStatusNames {
		statuses[name] = s
	}
	classes := map[string]string{}
	for _, ty := range gremlinsTypes {
		classes[ty.name] = ty.class
	}
	fixture, err := filepath.Abs(filepath.Join("testdata", "gremlins", "mini"))
	if err != nil {
		t.Fatal(err)
	}
	run := &Run{Module: rep.GoModule, Elapsed: 670255313 * time.Nanosecond, CoverElapsed: 200412068 * time.Nanosecond}
	run.Source = func(file string) []byte {
		data, err := os.ReadFile(filepath.Join(fixture, file))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	for _, f := range rep.Files {
		for _, m := range f.Mutations {
			parts := strings.SplitN(m.ID, ":", 3)
			fn := parts[1]
			repl := map[string]string{"INCREMENT_DECREMENT": "--", "INVERT_NEGATIVES": "+"}[m.Type]
			if m.Type == "CONDITIONALS_BOUNDARY" {
				repl = boundaryFlip(run.Source(f.FileName), m)
			}
			run.Mutants = append(run.Mutants, Mutant{
				File: f.FileName, Function: fn, Operator: classes[m.Type], Line: m.Line, Column: m.Column,
				EndLine: m.EndLine, EndColumn: m.EndColumn, Status: statuses[m.Status],
				Replacement: repl,
			})
		}
	}
	return run
}

func boundaryFlip(src []byte, m goldenMutation) string {
	line := strings.Split(string(src), "\n")[m.Line-1]
	return line[m.Column-1:m.EndColumn-1] + "="
}

func allEnabled() Gremlins {
	g := Gremlins{Enabled: map[string]bool{}}
	for _, ty := range gremlinsTypes {
		g.Enabled[ty.class] = gremlinsDefaults[ty.key]
	}
	return g
}

func keyOrder(t *testing.T, raw []byte) []string {
	t.Helper()
	var keys []string
	dec := json.NewDecoder(bytes.NewReader(raw))
	depth := 0
	for {
		tok, err := dec.Token()
		if err != nil {
			return keys
		}
		switch v := tok.(type) {
		case json.Delim:
			if v == '{' || v == '[' {
				depth++
			} else {
				depth--
			}
		case string:
			if depth == 1 {
				keys = append(keys, v)
			}
		}
	}
}

func normalizeJSON(t *testing.T, raw []byte) string {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	doc["elapsed_time"] = 0
	for _, f := range doc["files"].([]any) {
		ms := f.(map[string]any)["mutations"].([]any)
		sort.Slice(ms, func(i, j int) bool {
			return ms[i].(map[string]any)["id"].(string) < ms[j].(map[string]any)["id"].(string)
		})
	}
	out, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func TestGremlinsJSONMatchesPeerOutput(t *testing.T) {
	run := goldenRun(t)
	g := allEnabled()
	g.Prepare(run)
	got, err := g.GremlinsJSON(run)
	if err != nil {
		t.Fatal(err)
	}
	want := readGolden(t, "g1.json")
	if a, b := normalizeJSON(t, got), normalizeJSON(t, want); a != b {
		t.Fatalf("json differs\n got %s\nwant %s", a, b)
	}
	if a, b := strings.Join(keyOrder(t, got), ","), strings.Join(keyOrder(t, want), ","); a != b {
		t.Fatalf("top-level key order\n got %s\nwant %s", a, b)
	}
}

func TestGremlinsCIOutputMatchesPeerOutput(t *testing.T) {
	run := goldenRun(t)
	g := allEnabled()
	g.Prepare(run)
	want := strings.ReplaceAll(string(readGolden(t, "g1.ci")), "@DIR@", "/x")
	if got := GremlinsCI(run, "/x/g1.json"); got != want {
		t.Fatalf("ci output\n got %q\nwant %q", got, want)
	}
}

var (
	headerLine = regexp.MustCompile(`^\s*(LIVED|KILLED|NOT COVERED|TIMED OUT|NOT VIABLE|SKIPPED|ERRORED|RUNNABLE) [A-Z_]+ at `)
	noiseLine  = regexp.MustCompile(`^(Starting\.\.\.|go: |Gathering coverage|Mutation testing completed in|Dry run completed in|exit=)`)
)

func normalizeConsole(out string) []string {
	var blocks []string
	var tail []string
	var cur []string
	flush := func() {
		if len(cur) > 0 {
			blocks = append(blocks, strings.Join(cur, "\n"))
			cur = nil
		}
	}
	inSummary := false
	for _, line := range strings.Split(out, "\n") {
		switch {
		case noiseLine.MatchString(line):
			if strings.HasPrefix(line, "Mutation testing") || strings.HasPrefix(line, "Dry run") {
				flush()
				inSummary = true
			}
		case inSummary:
			if line != "" {
				tail = append(tail, line)
			}
		case headerLine.MatchString(line):
			flush()
			cur = []string{line}
		case line == "":
			flush()
		case len(cur) > 0:
			cur = append(cur, line)
		}
	}
	flush()
	sort.Strings(blocks)
	return append(blocks, tail...)
}

type consoleCase struct {
	golden string
	tune   func(*Gremlins, *Run)
	exit   int
}

func TestGremlinsConsoleMatchesPeerOutput(t *testing.T) {
	cases := []consoleCase{
		{"g1.out", func(*Gremlins, *Run) {}, 0},
		{"g_dry.out", func(g *Gremlins, r *Run) { g.DryRun, r.DryRun = true, true }, 0},
		{"g_stat.out", func(g *Gremlins, r *Run) { g.OutputStatuses, g.OutputDiffStatuses = "lc", "l" }, 0},
		{"g_thr.out", func(g *Gremlins, r *Run) { g.ThresholdEfficacy = 90 }, 10},
		{"g_mcov.out", func(g *Gremlins, r *Run) { g.ThresholdMCover = 99 }, 11},
		{"g_silent.out", func(g *Gremlins, r *Run) { g.Silent = true }, 0},
		{"g_ops.out", func(g *Gremlins, r *Run) {
			g.Enabled["logic"], g.Enabled["boundary"], g.Enabled["remove-self-assignments"] = true, false, false
		}, 0},
	}
	for _, c := range cases {
		t.Run(c.golden, func(t *testing.T) {
			run := goldenRun(t)
			g := allEnabled()
			c.tune(&g, run)
			var stdout, stderr bytes.Buffer
			code := g.WriteGremlins(&stdout, &stderr, run)
			want := string(readGolden(t, c.golden))
			if code != c.exit {
				t.Fatalf("exit = %d, want %d", code, c.exit)
			}
			if strings.Contains(want, "exit=") && !strings.Contains(want, "exit="+strconv.Itoa(c.exit)) {
				t.Fatalf("golden does not record exit %d", c.exit)
			}
			got := strings.Join(normalizeConsole(stdout.String()+withoutNotes(stderr.String())), "\n")
			if c.golden == "g_silent.out" {
				if stdout.Len() != 0 {
					t.Fatalf("silent run printed %q", stdout.String())
				}
				return
			}
			if w := strings.Join(normalizeConsole(want), "\n"); got != w {
				t.Fatalf("console differs\n--- got\n%s\n--- want\n%s", got, w)
			}
		})
	}
}

func TestHumanize(t *testing.T) {
	cases := map[time.Duration]string{
		670255313 * time.Nanosecond: "670 milliseconds 255 microseconds",
		406 * time.Microsecond:      "406 microseconds",
		1500 * time.Millisecond:     "1 second 500 milliseconds",
		0:                           "0 microseconds",
	}
	for d, want := range cases {
		if got := Humanize(d); got != want {
			t.Errorf("Humanize(%v) = %q, want %q", d, got, want)
		}
	}
}

func TestGremlinsInterruptedRunExits130WithoutReport(t *testing.T) {
	run := goldenRun(t)
	run.Interrupted = true
	run.Mutants[0].Status = Errored
	g := allEnabled()
	var stdout, stderr bytes.Buffer
	if code := g.WriteGremlins(&stdout, &stderr, run); code != 130 {
		t.Fatalf("exit = %d, want 130", code)
	}
	if strings.Contains(stdout.String(), "Mutation testing completed") || !strings.Contains(stdout.String(), "Shutting down gracefully...") || !strings.Contains(stdout.String(), "SKIPPED") || !strings.Contains(stderr.String(), "run interrupted") {
		t.Fatalf("stdout %q stderr %q", stdout.String(), stderr.String())
	}
}

func withoutNotes(s string) string {
	var keep []string
	for _, l := range strings.SplitAfter(s, "\n") {
		if !strings.HasPrefix(l, "vxaudit: note:") {
			keep = append(keep, l)
		}
	}
	return strings.Join(keep, "")
}

func TestGremlinsThresholdFailureNamesTheCountsAndTheCalibration(t *testing.T) {
	run := goldenRun(t)
	g := allEnabled()
	g.ThresholdEfficacy = 90
	var stdout, stderr bytes.Buffer
	if code := g.WriteGremlins(&stdout, &stderr, run); code != 10 {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(stderr.String(), "vxaudit: note: 2 killed, 4 lived, 1 not covered") || !strings.Contains(stderr.String(), "-update-baseline") {
		t.Fatalf("stderr %q", stderr.String())
	}
}
