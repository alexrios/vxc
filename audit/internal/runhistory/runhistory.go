// Package runhistory keeps per-test wall times and per-hash outcomes in one small JSON file, and quarantines the tests that flake.
package runhistory

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/versatile-sh/vxc/audit/internal/insights"
)

// Version is the schema version of the store file.
const Version = 1

const (
	maxSamples = 5
	maxHashes  = 8
)

// Store is the history file {"v":1,"t":{"<package>#<test>":{"ms":[wall times],"h":[{"h":hash,"p":passes,"f":fails}]}}}.
// Add fills it from any source, such as go test -json or a vxtest.report/v1 report.
type Store struct {
	Version int              `json:"v"`
	Tests   map[string]*Stat `json:"t"`
	Ratios  []float64        `json:"r,omitempty"`
	Savings []float64        `json:"s,omitempty"`
}

// Stat holds the last wall times of a test in milliseconds and the outcomes it had on its last content hashes.
type Stat struct {
	MS   []int64 `json:"ms"`
	Seen []Seen  `json:"h"`
}

// Seen counts the passes and fails of a test on one content hash of its package.
type Seen struct {
	Hash string `json:"h"`
	Pass int    `json:"p,omitempty"`
	Fail int    `json:"f,omitempty"`
}

// New returns an empty store.
func New() Store {
	return Store{Version: Version, Tests: map[string]*Stat{}}
}

func keyOf(k insights.Key) string {
	return k.Package + "#" + k.Name
}

func splitKey(s string) insights.Key {
	pkg, name, _ := strings.Cut(s, "#")
	return insights.Key{Package: pkg, Name: name}
}

// Load reads the store at path; a missing file is an empty store and another schema version is an error.
func Load(path string) (Store, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return New(), nil
	}
	if err != nil {
		return Store{}, fmt.Errorf("read history: %w", err)
	}
	var s Store
	if err := json.Unmarshal(data, &s); err != nil {
		return Store{}, fmt.Errorf("decode history: %w", err)
	}
	if s.Version != Version {
		return Store{}, fmt.Errorf("history version %d, want %d", s.Version, Version)
	}
	if s.Tests == nil {
		s.Tests = map[string]*Stat{}
	}
	return s, nil
}

// Save writes the store to path through a temporary file, with keys sorted so equal stores give equal bytes.
func Save(path string, s Store) error {
	data, err := json.Marshal(s)
	if err != nil {
		return fmt.Errorf("encode history: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".history-*")
	if err != nil {
		return fmt.Errorf("write history: %w", err)
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return fmt.Errorf("write history: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("write history: %w", err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("write history: %w", err)
	}
	return nil
}

// Observe records one run: the outcomes of go test -json and the content hash of each package they ran in.
// A test of a package without a hash keeps its time but adds no outcome evidence.
func (s *Store) Observe(hashes map[string]string, outcomes map[insights.Key]insights.Counts) {
	for k, c := range outcomes {
		s.Add(k.Package, k.Name, hashes[k.Package], c.Pass, c.Fail, c.ElapsedMS)
	}
}

// Add records one test result from any source, such as a vxtest.report/v1 report: its pass and fail counts, wall time and package hash.
func (s *Store) Add(pkg, name, hash string, pass, fail int, ms int64) {
	key := pkg + "#" + name
	st := s.Tests[key]
	if st == nil {
		st = &Stat{}
		s.Tests[key] = st
	}
	st.MS = append(st.MS, ms)
	if len(st.MS) > maxSamples {
		st.MS = st.MS[len(st.MS)-maxSamples:]
	}
	if hash != "" {
		st.see(hash, pass, fail)
	}
}

func (st *Stat) see(hash string, pass, fail int) {
	i := slices.IndexFunc(st.Seen, func(x Seen) bool { return x.Hash == hash })
	var cur Seen
	if i >= 0 {
		cur = st.Seen[i]
		st.Seen = slices.Delete(st.Seen, i, i+1)
	}
	cur.Hash = hash
	cur.Pass += pass
	cur.Fail += fail
	st.Seen = append(st.Seen, cur)
	if len(st.Seen) > maxHashes {
		st.Seen = st.Seen[len(st.Seen)-maxHashes:]
	}
}

// ObserveWall records how long a full run really took against what the cost model predicted, both in milliseconds.
func (s *Store) ObserveWall(predictedMS, actualMS int64) {
	if predictedMS <= 0 || actualMS <= 0 {
		return
	}
	s.Ratios = append(s.Ratios, float64(actualMS)/float64(predictedMS))
	if len(s.Ratios) > maxSamples {
		s.Ratios = s.Ratios[len(s.Ratios)-maxSamples:]
	}
}

// Calibration is the median real-to-predicted wall ratio of the last runs, kept within 0.25 and 8, or 1 before any run.
func (s Store) Calibration() float64 {
	if len(s.Ratios) == 0 {
		return 1
	}
	r := slices.Sorted(slices.Values(s.Ratios))
	return min(max(r[len(r)/2], 0.25), 8)
}

// ObserveSaving records the wall a selected run really saved against the saving the model predicted, both in milliseconds; a loss is kept as a ratio of zero.
func (s *Store) ObserveSaving(predictedMS, actualMS int64) {
	ratio := 0.0
	switch {
	case predictedMS > 0:
		ratio = max(float64(actualMS)/float64(predictedMS), 0)
	case actualMS > 0:
		ratio = 8
	}
	s.Savings = append(s.Savings, ratio)
	if len(s.Savings) > maxSamples {
		s.Savings = s.Savings[len(s.Savings)-maxSamples:]
	}
}

// SavingCalibration is the median real-to-predicted saving ratio of the last selected runs, kept within 0 and 8, or 1 before any.
func (s Store) SavingCalibration() float64 {
	if len(s.Savings) == 0 {
		return 1
	}
	r := slices.Sorted(slices.Values(s.Savings))
	return min(r[len(r)/2], 8)
}

// Retain drops the tests keep rejects, so deleted tests do not stay in the file for ever.
func (s *Store) Retain(keep func(pkg, name string) bool) {
	for key := range s.Tests {
		if k := splitKey(key); !keep(k.Package, k.Name) {
			delete(s.Tests, key)
		}
	}
}

// CostMS is the median of the last wall times of a test, and false when the test was never observed.
func (s Store) CostMS(pkg, name string) (int64, bool) {
	st := s.Tests[pkg+"#"+name]
	if st == nil || len(st.MS) == 0 {
		return 0, false
	}
	ms := slices.Sorted(slices.Values(st.MS))
	return ms[len(ms)/2], true
}

// Flaky reports whether a test both passed and failed on one content hash: the same code gave two outcomes.
func (s Store) Flaky(pkg, name string) bool {
	st := s.Tests[pkg+"#"+name]
	if st == nil {
		return false
	}
	return slices.ContainsFunc(st.Seen, func(x Seen) bool { return x.Pass > 0 && x.Fail > 0 })
}

// FlakyTests lists every quarantined test, sorted by package and name.
func (s Store) FlakyTests() []insights.Key {
	var out []insights.Key
	for key := range s.Tests {
		if k := splitKey(key); s.Flaky(k.Package, k.Name) {
			out = append(out, k)
		}
	}
	slices.SortFunc(out, func(a, b insights.Key) int {
		return strings.Compare(keyOf(a), keyOf(b))
	})
	return out
}

// Gate splits the failed tests of a run into those that must fail the build and those that are quarantined:
// a quarantined test still ran, but its failure never gates.
func (s Store) Gate(failed []insights.Key) (gating, quarantined []insights.Key) {
	for _, k := range failed {
		if s.Flaky(k.Package, k.Name) {
			quarantined = append(quarantined, k)
		} else {
			gating = append(gating, k)
		}
	}
	return gating, quarantined
}

// Report is the loud text for the quarantined failures of a run, empty when there are none.
func Report(quarantined []insights.Key) string {
	if len(quarantined) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "QUARANTINED: %d flaky test(s) failed and did not gate this run (same code passed and failed):\n", len(quarantined))
	for _, k := range quarantined {
		fmt.Fprintf(&b, "  %s.%s\n", k.Package, k.Name)
	}
	return b.String()
}

// Verdict is the outcome of a run once the history is applied.
type Verdict struct {
	Gating      []insights.Key
	Quarantined []insights.Key
	Broken      []string
}

// Pass reports whether the run may merge: no gating failure and no package that failed without a failing test.
func (v Verdict) Pass() bool {
	return len(v.Gating) == 0 && len(v.Broken) == 0
}

// Judge reads a go test -json stream and returns its verdict under s, without recording the run.
// A package that failed with no failing test, such as a build error, always gates.
func (s Store) Judge(stream []byte) (Verdict, error) {
	outcomes, err := insights.ParseGoTestJSON(bytes.NewReader(stream))
	if err != nil {
		return Verdict{}, err
	}
	broken, err := brokenPackages(stream, outcomes)
	if err != nil {
		return Verdict{}, err
	}
	var failed []insights.Key
	for k, c := range outcomes {
		if c.Fail > 0 {
			failed = append(failed, k)
		}
	}
	slices.SortFunc(failed, func(a, b insights.Key) int { return strings.Compare(keyOf(a), keyOf(b)) })
	gating, quarantined := s.Gate(failed)
	return Verdict{Gating: gating, Quarantined: quarantined, Broken: broken}, nil
}

func brokenPackages(stream []byte, outcomes map[insights.Key]insights.Counts) ([]string, error) {
	hasFailedTest := map[string]bool{}
	for k, c := range outcomes {
		if c.Fail > 0 {
			hasFailedTest[k.Package] = true
		}
	}
	var out []string
	dec := json.NewDecoder(bytes.NewReader(stream))
	for {
		var ev struct{ Action, Package, Test string }
		if err := dec.Decode(&ev); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return nil, fmt.Errorf("go test json: %w", err)
		}
		if ev.Action == insights.Fail && ev.Test == "" && ev.Package != "" && !hasFailedTest[ev.Package] && !slices.Contains(out, ev.Package) {
			out = append(out, ev.Package)
		}
	}
	return out, nil
}
