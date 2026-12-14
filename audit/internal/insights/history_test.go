package insights

import (
	"bytes"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/versatile-sh/vxc/audit/report"
)

func TestNewRunUsesReportAndOutcomes(t *testing.T) {
	rep := &report.Report{Summary: report.Summary{WallMS: 900}, Mutation: &report.Mutation{Tests: []report.TestResult{
		{Package: "ex/p", Name: "TestA", WallMS: 40, Kills: 3, UniqueKills: 1},
		{Package: "ex/p", Name: "TestB", WallMS: 60, Kills: 1},
	}}}
	outcomes := map[Key]Counts{{"ex/p", "TestB"}: {Pass: 1, Fail: 1}, {"ex/p", "TestGone"}: {Fail: 1, ElapsedMS: 7}}
	at := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	run := NewRun(rep, at, "abc123", outcomes)
	want := Run{At: at, Commit: "abc123", WallMS: 900, Tests: []TestRecord{
		{Package: "ex/p", Name: "TestA", WallMS: 40, Outcome: Pass, Kills: 3, UniqueKills: 1},
		{Package: "ex/p", Name: "TestB", WallMS: 60, Outcome: Flaky, Kills: 1},
		{Package: "ex/p", Name: "TestGone", WallMS: 7, Outcome: Fail},
	}}
	if !reflect.DeepEqual(run, want) {
		t.Fatalf("NewRun = %+v, want %+v", run, want)
	}
}

func TestNewRunWithoutMutation(t *testing.T) {
	run := NewRun(&report.Report{Summary: report.Summary{WallMS: 5}}, time.Time{}, "", nil)
	if run.WallMS != 5 || len(run.Tests) != 0 {
		t.Fatalf("run = %+v", run)
	}
}

func TestAppendAndLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "h", "history.jsonl")
	first := Run{WallMS: 1, Tests: []TestRecord{{Package: "p", Name: "TestA", WallMS: 2, Outcome: Pass}}}
	second := Run{WallMS: 3}
	for _, r := range []Run{first, second} {
		if err := Append(path, r); err != nil {
			t.Fatal(err)
		}
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].WallMS != 1 || got[1].WallMS != 3 || got[0].Tests[0].Name != "TestA" {
		t.Fatalf("Load = %+v", got)
	}
}

func TestLoadMissingStoreIsEmpty(t *testing.T) {
	runs, err := Load(filepath.Join(t.TempDir(), "none.jsonl"))
	if err != nil || len(runs) != 0 {
		t.Fatalf("Load missing = %v, %v", runs, err)
	}
}

func TestAppendKeepsOnlyLastMaxRuns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.jsonl")
	for i := 0; i < MaxRuns+5; i++ {
		if err := Append(path, Run{WallMS: int64(i)}); err != nil {
			t.Fatal(err)
		}
	}
	runs, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != MaxRuns || runs[0].WallMS != 5 || runs[len(runs)-1].WallMS != MaxRuns+4 {
		t.Fatalf("kept %d runs from %d to %d, want %d runs from 5 to %d", len(runs), runs[0].WallMS, runs[len(runs)-1].WallMS, MaxRuns, MaxRuns+4)
	}
}

func TestLoadReportsMalformedLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.jsonl")
	if err := appendLine(path, []byte("{broken")); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil || !bytes.Contains([]byte(err.Error()), []byte("line 1")) {
		t.Fatalf("Load malformed err = %v, want line 1 named", err)
	}
}
