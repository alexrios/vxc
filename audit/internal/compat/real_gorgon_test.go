package compat

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

const realDir = "/home/runner/work/_temp/fx"

func realGolden(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "gorgon", name))
	if err != nil {
		t.Fatal(err)
	}
	return []byte(strings.ReplaceAll(string(data), "@DIR@", realDir))
}

func realGorgonRun(t *testing.T) *Run {
	t.Helper()
	var doc struct {
		Mutants []gorgonJSONMutant `json:"mutants"`
	}
	if err := json.Unmarshal(realGolden(t, "mutation-results.json"), &doc); err != nil {
		t.Fatal(err)
	}
	status := map[string]Status{"killed": Killed, "survived": Lived, "timeout": TimedOut, "invalid": NotViable, "untested": NotCovered}
	run := &Run{}
	for _, m := range doc.Mutants {
		cm := Mutant{File: m.File, Line: m.Line, Column: m.Column, Type: m.Operator, Status: status[m.Status]}
		if m.KilledBy != "" {
			cm.KilledBy = []string{m.KilledBy}
		}
		run.Mutants = append(run.Mutants, cm)
	}
	return run
}

func TestGorgonJSONSarifAndBadgesAreByteIdenticalToThePeer(t *testing.T) {
	run := realGorgonRun(t)
	got, err := GorgonJSON(run)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(realGolden(t, "mutation-results.json")) {
		t.Errorf("json differs from the peer's:\n%s", got)
	}
	sarif, err := GorgonSARIF(run)
	if err != nil {
		t.Fatal(err)
	}
	if string(sarif) != string(realGolden(t, "mutation-results.sarif")) {
		t.Errorf("sarif differs from the peer's:\n%s", sarif)
	}
	stats := run.GorgonStats()
	if string(gorgonBadge(stats)) != string(realGolden(t, "mutation-badge.json")) {
		t.Errorf("badge json differs: %s", gorgonBadge(stats))
	}
	if gorgonBadgeSVG(stats.Score) != string(realGolden(t, "mutation-badge.svg")) {
		t.Errorf("badge svg differs: %s", gorgonBadgeSVG(stats.Score))
	}
}

var junitTime = regexp.MustCompile(` time="[0-9.e-]+"`)

func TestGorgonJUnitMatchesThePeerExceptTimings(t *testing.T) {
	got, err := GorgonJUnit(realGorgonRun(t))
	if err != nil {
		t.Fatal(err)
	}
	norm := func(b []byte) string { return junitTime.ReplaceAllString(string(b), "") }
	want := realGolden(t, "mutation-results.xml")
	if !strings.HasSuffix(string(want), "\n") {
		want = append(want, '\n')
	}
	if norm(append([]byte(nil), got...)) != strings.TrimSuffix(norm(want), "\n") && norm(got) != norm(want) {
		t.Errorf("junit differs from the peer's:\n%s", got)
	}
}

func TestGorgonTextMatchesThePeerExceptTimings(t *testing.T) {
	run := realGorgonRun(t)
	run.Source = func(string) []byte {
		data, err := os.ReadFile(filepath.Join("testdata", "gremlins", "mini", "calc.go"))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	for i := range run.Mutants {
		run.Mutants[i].ID = itoa(i + 1)
		run.Mutants[i].Wall = time.Millisecond
	}
	var b strings.Builder
	if err := (Gorgon{ShowKilled: true, ShowSurvived: true}).writeText(&b, run, run.GorgonStats()); err != nil {
		t.Fatal(err)
	}
	timing := regexp.MustCompile(`\(\d+ms\)`)
	want := timing.ReplaceAllString(string(realGolden(t, "report.txt")), "(Tms)")
	got := timing.ReplaceAllString(b.String(), "(Tms)")
	if strings.TrimSpace(got) != strings.TrimSpace(want) {
		t.Errorf("text differs from the peer's:\n--- got\n%s\n--- want\n%s", got, want)
	}
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}
