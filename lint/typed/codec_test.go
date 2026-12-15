package typed

import (
	"math/rand/v2"
	"reflect"
	"testing"
)

func TestEntryCodecRoundTripsAndRejectsTruncation(t *testing.T) {
	e := entry{Out: [32]byte{1, 2, 3}, DepErrors: true, Facts: true, FixesSaved: true, HasFixes: true, Findings: []finding{
		{File: "/m/a.go", Line: 3, Col: 7, Offset: 41, Rule: "printf", Message: "bad %d", Pkg: "m", Seq: 7},
		{File: "/m/b.go", Line: 6, Col: 9, Rule: "revive", Message: "indent-error-flow: x", From: 6, To: 8},
		{File: "/m/é.go", Line: 1 << 20, Rule: "SA1000"},
	}}
	raw, err := e.encode()
	if err != nil {
		t.Fatal(err)
	}
	got, ok := decodeEntry(raw)
	if !ok || !reflect.DeepEqual(got, e) {
		t.Fatalf("decoded %+v, %v; want %+v", got, ok, e)
	}
	for i := range raw {
		if _, ok := decodeEntry(raw[:i]); ok {
			t.Fatalf("a %d-byte prefix of a %d-byte entry decoded", i, len(raw))
		}
	}
	clean := entry{Out: [32]byte{4, 5, 6}, FixesSaved: true, HasFixes: false}
	rawClean, err := clean.encode()
	if err != nil {
		t.Fatal(err)
	}
	gotClean, ok := decodeEntry(rawClean)
	if !ok || !gotClean.FixesSaved || gotClean.HasFixes {
		t.Fatalf("decoded clean entry = %+v, %v; want FixesSaved=true HasFixes=false", gotClean, ok)
	}
}

func TestFactSetCodecRoundTrips(t *testing.T) {
	s := factSet{Heads: []factHead{{"printf", "F", "*printf.isWrapper"}, {"ctrlflow", "", "*ctrlflow.noReturn"}}, Stream: []byte{9, 8, 7}}
	raw, err := s.encode()
	if err != nil {
		t.Fatal(err)
	}
	got, ok := decodeFactSet(raw)
	if !ok || !reflect.DeepEqual(got, s) {
		t.Fatalf("decoded %+v, %v; want %+v", got, ok, s)
	}
}

func TestCodecDecodersNeverPanicOnGarbage(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for range 20000 {
		b := make([]byte, r.IntN(80))
		for i := range b {
			b[i] = byte(r.Uint32())
		}
		decodeEntry(b)
		decodeFactSet(b)
	}
}

func TestEntryCodecRefusesWhatItCannotRoundTrip(t *testing.T) {
	if _, err := (entry{Findings: []finding{{Line: -1}}}).encode(); err == nil {
		t.Fatal("a negative line encoded")
	}
}

func TestPackageListingCodecRoundTrips(t *testing.T) {
	mod := &Module{Path: "example.com/m", Dir: "/m", GoVersion: "1.22", Main: true, Replace: &Module{Path: "example.com/r", Version: "v1.0.0"}}
	pkgs := []*Package{
		{ID: "example.com/m/p", Name: "p", Dir: "/m/p", GoFiles: []string{"p.go", "q.go"}, Imports: []string{"fmt", "example.com/m/q"}, Module: mod},
		{ID: "example.com/m/p [example.com/m/p.test]", Name: "p", Dir: "/m/p", GoFiles: []string{"p.go", "p_test.go"}, ImportMap: map[string]string{"example.com/m/q": "example.com/m/q [example.com/m/p.test]"}, ForTest: "example.com/m/p", Module: mod},
		{ID: "fmt", Name: "fmt", Dir: "/goroot/src/fmt", GoFiles: []string{"print.go"}, DepOnly: true, Standard: true},
		{ID: "example.com/m/bad", Error: &struct{ Err string }{"no Go files"}},
	}
	raw, err := encodePackages(pkgs)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := decodePackages(raw)
	if !ok || !reflect.DeepEqual(got, pkgs) {
		t.Fatalf("decoded %+v, %v", got, ok)
	}
	for i := range raw {
		if _, ok := decodePackages(raw[:i]); ok {
			t.Fatalf("a %d-byte prefix of a %d-byte listing decoded", i, len(raw))
		}
	}
}
