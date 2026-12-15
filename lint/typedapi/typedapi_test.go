package typedapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/kit/port"
	"github.com/versatile-sh/vxc/lint/typedapi"
)

func roundTrip(t *testing.T, r typedapi.Request) (typedapi.Outcome, error) {
	t.Helper()
	var req, rep bytes.Buffer
	if _, err := typedapi.Ask(&req, strings.NewReader(`{"Outcome":{},"Err":""}`), r); err != nil {
		t.Fatal(err)
	}
	if _, err := typedapi.RespondContext(context.Background(), &req, &rep, func(context.Context, typedapi.Request) (typedapi.Outcome, error) {
		return typedapi.Outcome{Errors: []string{"ran"}}, nil
	}); err != nil {
		t.Fatal(err)
	}
	return typedapi.Ask(&bytes.Buffer{}, &rep, typedapi.Request{})
}

func TestRespond(t *testing.T) {
	o, err := roundTrip(t, typedapi.Request{Build: typedapi.Release()})
	if err != nil || len(o.Errors) != 1 {
		t.Fatalf("same release: %v, %v", o, err)
	}
	if testing.Short() || typedapi.Release() == "" {
		t.Skip("no build information")
	}
	if _, err := roundTrip(t, typedapi.Request{Build: "v0.0.0-other"}); err == nil || !strings.Contains(err.Error(), "same release") {
		t.Fatalf("other release: %v", err)
	}
}

func TestSelectExpandsGroups(t *testing.T) {
	got, err := typedapi.Select([]string{"govet", "printf", "errstring"})
	if err != nil || len(got) != len(typedapi.GovetDefaults)+1 || got[0].Name != "appends" || got[0].Linter != "govet" {
		t.Fatalf("Select = %v, %v", got, err)
	}
	all, err := typedapi.Select([]string{"all"})
	if err != nil || len(all) != len(typedapi.Names()) {
		t.Fatalf("Select(all) = %d analyzers, %v; want %d", len(all), err, len(typedapi.Names()))
	}
	if _, err := typedapi.Select([]string{"nope"}); err == nil || !strings.Contains(err.Error(), `unknown typed analyzer "nope"`) {
		t.Fatalf("unknown: %v", err)
	}
}

func TestRespondKeepsTheExitCodeOfAExitError(t *testing.T) {
	var req, rep bytes.Buffer
	if _, err := typedapi.Ask(&req, strings.NewReader(`{"Outcome":{},"Err":""}`), typedapi.Request{}); err != nil {
		t.Fatal(err)
	}
	if _, err := typedapi.RespondContext(context.Background(), &req, &rep, func(context.Context, typedapi.Request) (typedapi.Outcome, error) {
		return typedapi.Outcome{}, &typedapi.ExitError{Code: 7, Err: errors.New("cannot find rule")}
	}); err != nil {
		t.Fatal(err)
	}
	_, err := typedapi.Ask(&bytes.Buffer{}, &rep, typedapi.Request{})
	if se, ok := errors.AsType[*typedapi.ExitError](err); !ok || se.Code != 7 || se.Error() != "cannot find rule" {
		t.Fatalf("Ask = %v", err)
	}
}

func TestLinesCategoryRoundTrips(t *testing.T) {
	for _, c := range []struct {
		category     string
		lineOnly, ok bool
		to           int
	}{
		{typedapi.LinesCategory(8, false), false, true, 8},
		{typedapi.LinesCategory(0, true), true, true, 0},
		{typedapi.LineOnly, true, false, 0},
		{"G304", false, false, 0},
		{"", false, false, 0},
		{"vxc:lines:-1", false, false, 0},
	} {
		lineOnly, to, ok := typedapi.ParseCategory(c.category)
		if lineOnly != c.lineOnly || to != c.to || ok != c.ok {
			t.Errorf("ParseCategory(%q) = %v, %d, %v; want %v, %d, %v", c.category, lineOnly, to, ok, c.lineOnly, c.to, c.ok)
		}
	}
}

func TestWorkerReturnsPanicDetailsWithBrokenDirectories(t *testing.T) {
	var req, rep bytes.Buffer
	if _, err := typedapi.Ask(&req, strings.NewReader("{}"), typedapi.Request{Golangci: true, Patterns: []string{"./p"}}); err != nil {
		t.Fatal(err)
	}
	want := typedapi.AnalyzerPanicError{Analyzer: "check", Package: "p", Initial: true, Message: "boom", Stack: "trace\n"}
	_, err := typedapi.RespondContext(t.Context(), &req, &rep, func(_ context.Context, r typedapi.Request) (typedapi.Outcome, error) {
		if !r.Golangci || len(r.Patterns) != 1 || r.Patterns[0] != "./p" {
			return typedapi.Outcome{}, errors.New("worker lost mode or package patterns")
		}
		return typedapi.Outcome{Panic: &want, BrokenDirs: []string{"q"}}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := typedapi.Ask(&bytes.Buffer{}, &rep, typedapi.Request{})
	if err != nil || got.Panic == nil || *got.Panic != want || len(got.BrokenDirs) != 1 || got.BrokenDirs[0] != "q" {
		t.Fatalf("worker returned %+v, %v", got, err)
	}
}

func TestCollectFixesRoundTripsAndOmitsWhenOff(t *testing.T) {
	rawReq, err := json.Marshal(typedapi.Request{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(rawReq), "CollectFixes") {
		t.Fatalf("CollectFixes should be omitted when false: %s", rawReq)
	}
	rawOut, err := json.Marshal(typedapi.Outcome{})
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"Fixes", "PkgNames", "FileHashes"} {
		if strings.Contains(string(rawOut), field) {
			t.Fatalf("%s should be omitted when empty: %s", field, rawOut)
		}
	}
	wantFixes := []port.FindingFix{{
		Finding: 0,
		Fixes: []port.SuggestedFix{{
			Message: "replace",
			Edits:   []port.TextEdit{{File: "/m/a.go", Start: 4, End: 15, NewText: []byte("any")}},
		}},
	}}
	wantPkgs := map[string]map[string]string{"/m": {"fmt": "fmt"}}
	wantHashes := map[string][32]byte{"/m/a.go": {9, 8, 7}}
	var req, rep bytes.Buffer
	if _, err := typedapi.Ask(&req, strings.NewReader("{}"), typedapi.Request{CollectFixes: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := typedapi.RespondContext(t.Context(), &req, &rep, func(_ context.Context, r typedapi.Request) (typedapi.Outcome, error) {
		if !r.CollectFixes {
			return typedapi.Outcome{}, errors.New("lost CollectFixes")
		}
		return typedapi.Outcome{Fixes: wantFixes, PkgNames: wantPkgs, FileHashes: wantHashes}, nil
	}); err != nil {
		t.Fatal(err)
	}
	got, err := typedapi.Ask(&bytes.Buffer{}, &rep, typedapi.Request{})
	if err != nil || !reflect.DeepEqual(got.Fixes, wantFixes) || !reflect.DeepEqual(got.PkgNames, wantPkgs) || !reflect.DeepEqual(got.FileHashes, wantHashes) {
		t.Fatalf("got %+v, err=%v", got, err)
	}
}
