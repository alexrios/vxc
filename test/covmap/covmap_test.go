package covmap

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const profile = `mode: set
x/a/a.go:5.10,7.2 1 1
x/a/a.go:9.10,11.2 2 0
x/a/b.go:3.1,4.2 1 1
`

func learned(t *testing.T) *Map {
	t.Helper()
	blocks, err := ParseProfile(strings.NewReader(profile))
	if err != nil {
		t.Fatal(err)
	}
	m := New("tree", "args")
	m.AddKnown(blocks)
	m.Seal()
	m.Add("x/b", "TestA", blocks)
	m.Add("x/b", "TestNone", []Block{{File: "x/a/b.go", Start: 3, End: 4}})
	return m
}

func TestParseProfileReadsLinesAndHits(t *testing.T) {
	got, err := ParseProfile(strings.NewReader(profile))
	if err != nil || len(got) != 3 || got[0] != (Block{File: "x/a/a.go", Start: 5, End: 7, Hit: true}) || got[1].Hit {
		t.Fatalf("got %v %v", got, err)
	}
}

func TestParseProfileRejectsAMalformedLine(t *testing.T) {
	if _, err := ParseProfile(strings.NewReader("mode: set\nnot a block\n")); err == nil {
		t.Fatal("want an error")
	}
}

func TestNarrowKeepsTheTestsThatRanTheSpan(t *testing.T) {
	m := learned(t)
	got := m.Narrow("x/b", []string{"TestA", "TestNone"}, []Span{{File: "x/a/a.go", Start: 4, End: 8}})
	if want := []string{"TestA"}; !slices.Equal(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestNarrowKeepsATestWithoutAnEntry(t *testing.T) {
	m := learned(t)
	got := m.Narrow("x/b", []string{"TestNew", "TestNone"}, []Span{{File: "x/a/a.go", Start: 5, End: 5}})
	if want := []string{"TestNew"}; !slices.Equal(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestNarrowIgnoresABlockThatDidNotRun(t *testing.T) {
	m := learned(t)
	m.Add("x/b", "TestZero", []Block{{File: "x/a/a.go", Start: 9, End: 11, Hit: false}})
	if got := m.Narrow("x/b", []string{"TestZero"}, []Span{{File: "x/a/a.go", Start: 9, End: 11}}); len(got) != 0 {
		t.Fatalf("got %v want none", got)
	}
}

func TestMeasuredNeedsABlockInsideTheSpan(t *testing.T) {
	m := learned(t)
	for name, c := range map[string]struct {
		spans []Span
		want  bool
	}{
		"block of the file":   {[]Span{{File: "x/a/a.go", Start: 6, End: 6}}, true},
		"unrun block":         {[]Span{{File: "x/a/a.go", Start: 10, End: 10}}, true},
		"lines between":       {[]Span{{File: "x/a/a.go", Start: 8, End: 8}}, false},
		"file never profiled": {[]Span{{File: "x/a/c.go", Start: 1, End: 9}}, false},
		"one span unmeasured": {[]Span{{File: "x/a/a.go", Start: 6, End: 6}, {File: "x/a/c.go", Start: 1, End: 9}}, false},
		"no span":             {nil, false},
	} {
		if got := m.Measured(c.spans); got != c.want {
			t.Errorf("%s: got %v want %v", name, got, c.want)
		}
	}
}

func TestSaveLoadRoundTrips(t *testing.T) {
	m := learned(t)
	path := filepath.Join(t.TempDir(), "sub", "m.gz")
	if err := m.Save(path); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil || got.Tree != "tree" || got.Args != "args" || !got.Has("x/b", "TestA") || got.Has("x/b", "TestNew") {
		t.Fatalf("got %+v %v", got, err)
	}
	span := []Span{{File: "x/a/a.go", Start: 5, End: 5}}
	if !got.Measured(span) || !slices.Equal(got.Narrow("x/b", []string{"TestA", "TestNone"}, span), []string{"TestA"}) {
		t.Fatal("loaded map answers differently")
	}
}

func TestSkippedShareIsTheLowerQuartileShareOfTestsThatNeverTouchedAFile(t *testing.T) {
	m := New("t", "a")
	m.AddKnown([]Block{{File: "p/a.go", Start: 1, End: 5, Hit: true}, {File: "p/b.go", Start: 1, End: 5, Hit: true}})
	m.Add("p", "TestA", []Block{{File: "p/a.go", Start: 1, End: 5, Hit: true}})
	m.Add("p", "TestB", []Block{{File: "p/a.go", Start: 1, End: 5, Hit: true}, {File: "p/b.go", Start: 1, End: 5, Hit: true}})
	m.Seal()
	if got := m.SkippedShare(); got != 0 {
		t.Fatalf("got %v, want 0: the lower quartile of the two files (0 and 0.5) is the first", got)
	}
}

func TestSkippedShareOfAnEmptyMapIsZero(t *testing.T) {
	if got := New("t", "a").SkippedShare(); got != 0 {
		t.Fatalf("got %v, want 0", got)
	}
}

func TestSkippedShareOfNamedFilesIsTheirMean(t *testing.T) {
	m := New("t", "a")
	m.AddKnown([]Block{{File: "p/a.go", Start: 1, End: 5, Hit: true}, {File: "p/b.go", Start: 1, End: 5, Hit: true}})
	m.Add("p", "TestA", []Block{{File: "p/a.go", Start: 1, End: 5, Hit: true}})
	m.Add("p", "TestB", []Block{{File: "p/a.go", Start: 1, End: 5, Hit: true}, {File: "p/b.go", Start: 1, End: 5, Hit: true}})
	m.Seal()
	if got := m.SkippedShare("p/b.go", "p/gone.go"); got != 0.5 {
		t.Fatalf("got %v, want 0.5: only b.go is known, and one of two tests never ran it", got)
	}
}
