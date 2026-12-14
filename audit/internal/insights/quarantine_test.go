package insights

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestQuarantineAddReplacesSameTest(t *testing.T) {
	q := Quarantine{Version: 1}.Add(Entry{Package: "p", Test: "TestA", Owner: "x", Reason: "old", Expires: "2027-01-01"})
	q = q.Add(Entry{Package: "p", Test: "TestA", Owner: "y", Reason: "new", Expires: "2027-02-01"})
	if len(q.Entries) != 1 || q.Entries[0].Reason != "new" {
		t.Fatalf("Add = %+v, want one entry replaced", q.Entries)
	}
}

func TestQuarantineRemoveCountsDropped(t *testing.T) {
	q := Quarantine{Version: 1, Entries: []Entry{
		{Package: "p", Test: "TestA"},
		{Package: "q", Test: "TestA"},
		{Package: "p", Test: "TestB"},
	}}
	out, n := q.Remove("p", "TestA")
	if n != 1 || len(out.Entries) != 2 {
		t.Fatalf("Remove(p, TestA) dropped %d, left %+v", n, out.Entries)
	}
	out, n = q.Remove("", "TestA")
	if n != 2 || len(out.Entries) != 1 || out.Entries[0].Test != "TestB" {
		t.Fatalf("Remove(all, TestA) dropped %d, left %+v", n, out.Entries)
	}
}

func TestQuarantineSplitActiveAndExpired(t *testing.T) {
	q := Quarantine{Version: 1, Entries: []Entry{
		{Package: "p", Test: "TestOnDay", Expires: "2026-12-10"},
		{Package: "p", Test: "TestLate", Expires: "2026-12-09"},
		{Package: "p", Test: "TestFuture", Expires: "2027-01-01"},
	}}
	now := time.Date(2026, 12, 10, 23, 0, 0, 0, time.UTC)
	active, expired, err := q.Split(now)
	if err != nil {
		t.Fatal(err)
	}
	if len(active) != 2 || active[0].Test != "TestOnDay" || active[1].Test != "TestFuture" {
		t.Fatalf("active = %+v", active)
	}
	if len(expired) != 1 || expired[0].Test != "TestLate" {
		t.Fatalf("expired = %+v", expired)
	}
}

func TestQuarantineSplitRejectsBadDate(t *testing.T) {
	q := Quarantine{Entries: []Entry{{Package: "p", Test: "TestA", Expires: "next week"}}}
	if _, _, err := q.Split(time.Now()); err == nil {
		t.Fatal("want error for a bad expiry date")
	}
}

func TestSkipPatternQuotesAndSorts(t *testing.T) {
	entries := []Entry{{Test: "TestB"}, {Test: "TestA.x"}, {Test: "TestB"}}
	if got, want := SkipPattern(entries), `^(TestA\.x|TestB)$`; got != want {
		t.Fatalf("SkipPattern = %q, want %q", got, want)
	}
}

func TestSkipPatternEmptyMatchesNothing(t *testing.T) {
	if got := SkipPattern(nil); got != "^$" {
		t.Fatalf("SkipPattern(nil) = %q, want ^$", got)
	}
}

func TestEntryValidate(t *testing.T) {
	ok := Entry{Package: "p", Test: "TestA", Reason: "flaky", Owner: "team", Expires: "2027-01-31"}
	if err := ok.Validate(); err != nil {
		t.Fatalf("valid entry: %v", err)
	}
	for name, e := range map[string]Entry{
		"no test":    {Reason: "r", Owner: "o", Expires: "2027-01-31"},
		"no owner":   {Test: "T", Reason: "r", Expires: "2027-01-31"},
		"no reason":  {Test: "T", Owner: "o", Expires: "2027-01-31"},
		"bad expiry": {Test: "T", Reason: "r", Owner: "o", Expires: "31/01/2027"},
	} {
		if err := e.Validate(); err == nil {
			t.Fatalf("%s: want error", name)
		}
	}
}

func TestFromFlakyBuildsEntries(t *testing.T) {
	got := FromFlaky([]FlakyScore{{Package: "p", Name: "TestF", Score: 0.3}}, "team", "flaky in insights", "2027-01-31")
	want := []Entry{{Package: "p", Test: "TestF", Reason: "flaky in insights", Owner: "team", Expires: "2027-01-31"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("FromFlaky = %+v", got)
	}
}

func TestDefaultExpiry(t *testing.T) {
	if got := DefaultExpiry(time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC), 30); got != "2027-01-09" {
		t.Fatalf("DefaultExpiry = %q, want 2027-01-09", got)
	}
}

func TestSaveAndLoadQuarantineRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), QuarantineFile)
	q := Quarantine{Version: 1, Entries: []Entry{{Package: "p", Test: "TestB", Reason: "r", Owner: "o", Expires: "2027-01-01"}, {Package: "p", Test: "TestA", Reason: "r", Owner: "o", Expires: "2027-01-01"}}}
	if err := SaveQuarantine(path, q); err != nil {
		t.Fatal(err)
	}
	got, err := LoadQuarantine(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Entries) != 2 || got.Entries[0].Test != "TestA" {
		t.Fatalf("Load = %+v, want sorted entries", got.Entries)
	}
}

func TestLoadMissingQuarantineIsEmpty(t *testing.T) {
	got, err := LoadQuarantine(filepath.Join(t.TempDir(), QuarantineFile))
	if err != nil || len(got.Entries) != 0 || got.Version != 1 {
		t.Fatalf("missing quarantine = %+v, %v", got, err)
	}
}

func TestLoadQuarantineRejectsBrokenJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), QuarantineFile)
	if err := os.WriteFile(path, []byte("{nope"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadQuarantine(path); err == nil || !strings.Contains(err.Error(), "parse quarantine") {
		t.Fatalf("want parse error, got %v", err)
	}
}
