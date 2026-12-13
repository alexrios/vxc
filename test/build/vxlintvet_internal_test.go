package build

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func fakeWorker(t *testing.T, body string) (exe, log string) {
	t.Helper()
	dir := t.TempDir()
	log = filepath.Join(dir, "spawns")
	exe = filepath.Join(dir, "vxlint")
	script := "#!/bin/sh\necho \"$@\" >> " + log + "\n" + body + "\n"
	if err := os.WriteFile(exe, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	return exe, log
}

func fixtureBatch(t *testing.T, vx *vxlintRun) (*Batch, Package) {
	t.Helper()
	dir := "/work/a"
	p := Package{ImportPath: "ex/a"}
	deps := map[string]listed{
		"ex/a [ex/a.test]": {ImportPath: "ex/a [ex/a.test]", listedVet: listedVet{Dir: dir, GoFiles: []string{"a.go", "a_test.go"}}},
	}
	return &Batch{deps: deps, tests: func() (map[string]listed, error) { return nil, nil }, vx: vx}, p
}

const cannedFindings = `{"Outcome":{"Findings":[` +
	`{"Pos":{"Filename":"/work/a/a_test.go","Line":9,"Column":2},"Rule":"printf","Message":"second"},` +
	`{"Pos":{"Filename":"/work/a/a_test.go","Line":6,"Column":10},"Rule":"atomic","Message":"first"},` +
	`{"Pos":{"Filename":"/work/other/o.go","Line":1,"Column":1},"Rule":"printf","Message":"not mine"}]}}`

func TestVxlintFindingsBecomeVetOutputOfTheirOwnPackageOrderedByAnalyzer(t *testing.T) {
	exe, _ := fakeWorker(t, "cat >/dev/null\necho '"+cannedFindings+"'")
	b, p := fixtureBatch(t, startVxlint(t.Context(), exe, t.TempDir(), nil, []string{"ex/a"}, []string{"atomic", "printf"}))
	err := b.vxlintVet(p)
	ve, ok := asVetError(err)
	if !ok {
		t.Fatalf("want a VetError, got %v", err)
	}
	want := "/work/a/a_test.go:6:10: first\n/work/a/a_test.go:9:2: second\n"
	if ve.Package != "ex/a [ex/a.test]" || ve.Output != want {
		t.Fatalf("got %q %q, want the test variant and %q", ve.Package, ve.Output, want)
	}
}

func TestOneWorkerServesEveryPackageAndNoGoVetRuns(t *testing.T) {
	exe, spawns := fakeWorker(t, "cat >/dev/null\necho '{\"Outcome\":{}}'")
	b, p := fixtureBatch(t, startVxlint(t.Context(), exe, t.TempDir(), nil, []string{"ex/a", "ex/b"}, []string{"printf"}))
	for range 5 {
		if err := b.vxlintVet(p); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := os.ReadFile(spawns)
	if err != nil {
		t.Fatal(err)
	}
	if lines := strings.Count(string(raw), "\n"); lines != 1 || !strings.Contains(string(raw), vxlintWorkerCommand) {
		t.Fatalf("the worker must start once per run, in worker mode: %q", raw)
	}
	if b.vetter != nil {
		t.Fatal("the go vet engine was created under the vxlint engine")
	}
}

func TestAWorkerKilledMidRunIsAClearErrorNotAHang(t *testing.T) {
	exe, _ := fakeWorker(t, "cat >/dev/null\necho partial >&2\nkill -9 $$")
	b, p := fixtureBatch(t, startVxlint(t.Context(), exe, t.TempDir(), nil, []string{"ex/a"}, []string{"printf"}))
	done := make(chan error, 1)
	go func() { done <- b.vxlintVet(p) }()
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "before it answered") || !strings.Contains(err.Error(), "partial") {
			t.Fatalf("got %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the run hung on a dead worker")
	}
}

func TestASilentWorkerIsStoppedWithAClearError(t *testing.T) {
	old := workerSilence
	workerSilence = 300 * time.Millisecond
	t.Cleanup(func() { workerSilence = old })
	exe, _ := fakeWorker(t, "cat >/dev/null\nexec sleep 60")
	b, p := fixtureBatch(t, startVxlint(t.Context(), exe, t.TempDir(), nil, []string{"ex/a"}, []string{"printf"}))
	start := time.Now()
	err := b.vxlintVet(p)
	if err == nil || !strings.Contains(err.Error(), "went silent") || time.Since(start) > 10*time.Second {
		t.Fatalf("got %v after %s", err, time.Since(start))
	}
}

func TestAWorkerThatCannotCheckTheTreeAsksForTheGoBuild(t *testing.T) {
	exe, _ := fakeWorker(t, "cat >/dev/null\necho '{\"Outcome\":{\"Errors\":[\"a.go:1: undefined: x\"]}}'")
	b, p := fixtureBatch(t, startVxlint(t.Context(), exe, t.TempDir(), nil, []string{"ex/a"}, []string{"printf"}))
	if err := b.vxlintVet(p); err == nil || !strings.Contains(err.Error(), ErrUnsupported.Error()) {
		t.Fatalf("got %v", err)
	}
}

func asVetError(err error) (*VetError, bool) { return errors.AsType[*VetError](err) }

func TestTheWorkerRequestCarriesTheFactCacheTheRemoteAndTheTags(t *testing.T) {
	captured := filepath.Join(t.TempDir(), "request")
	exe, _ := fakeWorker(t, "cat >"+captured+"\necho '{\"Outcome\":{}}'")
	facts := vxlintFacts{Dir: "/cache/vxtest/vetfacts", Remote: "https://cache.example/vxtest", Tags: []string{"integration"}}
	b, p := fixtureBatch(t, startVxlintWith(t.Context(), exe, t.TempDir(), nil, []string{"ex/a"}, []string{"printf"}, facts))
	if err := b.vxlintVet(p); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(captured)
	if err != nil {
		t.Fatal(err)
	}
	var got vxlintRequest
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.CacheDir != facts.Dir || got.NoCache || got.Remote != facts.Remote || !slices.Equal(got.Tags, facts.Tags) {
		t.Fatalf("request %+v", got)
	}
}

func TestWithoutAFactCacheDirectoryTheWorkerRunsWithNoCache(t *testing.T) {
	captured := filepath.Join(t.TempDir(), "request")
	exe, _ := fakeWorker(t, "cat >"+captured+"\necho '{\"Outcome\":{}}'")
	b, p := fixtureBatch(t, startVxlint(t.Context(), exe, t.TempDir(), nil, []string{"ex/a"}, []string{"printf"}))
	if err := b.vxlintVet(p); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(captured)
	var got vxlintRequest
	if err := json.Unmarshal(raw, &got); err != nil || !got.NoCache || got.CacheDir != "" {
		t.Fatalf("request %s: %v; the worker must not fall back to the user cache directory", raw, err)
	}
}
