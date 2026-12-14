// Package covmap holds the lines each top-level test executed at one tree, learned from Go coverage profiles, and
// narrows a test list to the tests that executed a changed span.
package covmap

import (
	"bufio"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// Block is one coverage block: a file named by import path plus file name, its line range and whether it ran.
type Block struct {
	File       string
	Start, End int
	Hit        bool
}

// Span is a line range of a file at the learned tree.
type Span struct {
	File       string
	Start, End int
}

// Map is the executed blocks of every learned test and every block the instrumented packages hold. Tree and Args key it.
type Map struct {
	Tree  string              `json:"tree"`
	Args  string              `json:"args"`
	Files []string            `json:"files"`
	Known []int32             `json:"known"`
	Tests map[string]PkgTests `json:"tests"`
	idx   map[string]int32
}

// PkgTests maps a top-level test name to its executed blocks as flat triples of file index, first and last line.
type PkgTests map[string][]int32

// New returns an empty Map for a tree and a go test argument key.
func New(tree, args string) *Map {
	return &Map{Tree: tree, Args: args, Tests: map[string]PkgTests{}, idx: map[string]int32{}}
}

func (m *Map) index() {
	if m.idx == nil {
		m.idx = make(map[string]int32, len(m.Files))
		for i, f := range m.Files {
			m.idx[f] = int32(i)
		}
	}
}

func (m *Map) file(name string) int32 {
	m.index()
	if i, ok := m.idx[name]; ok {
		return i
	}
	i := int32(len(m.Files))
	m.Files = append(m.Files, name)
	m.idx[name] = i
	return i
}

// ParseProfile reads a Go coverage profile of any mode.
func ParseProfile(r io.Reader) ([]Block, error) {
	var out []Block
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	for sc.Scan() {
		line := sc.Text()
		if line == "" || strings.HasPrefix(line, "mode:") {
			continue
		}
		colon := strings.LastIndex(line, ":")
		f := strings.Fields(line[colon+1:])
		if colon < 0 || len(f) != 3 {
			return nil, fmt.Errorf("malformed coverage line %q", line)
		}
		from, to, ok := strings.Cut(f[0], ",")
		if !ok {
			return nil, fmt.Errorf("malformed coverage range %q", line)
		}
		s, e := lineOf(from), lineOf(to)
		n, err := strconv.Atoi(f[2])
		if s < 0 || e < 0 || err != nil {
			return nil, fmt.Errorf("malformed coverage line %q", line)
		}
		out = append(out, Block{File: line[:colon], Start: s, End: e, Hit: n > 0})
	}
	return out, sc.Err()
}

func lineOf(pos string) int {
	l, _, _ := strings.Cut(pos, ".")
	n, err := strconv.Atoi(l)
	if err != nil {
		return -1
	}
	return n
}

// AddKnown records every block of a profile, run or not, so a span can be told apart from code the profile never saw.
func (m *Map) AddKnown(blocks []Block) {
	for _, b := range blocks {
		m.Known = append(m.Known, m.file(b.File), int32(b.Start), int32(b.End))
	}
}

// Seal sorts and deduplicates the known blocks; call it once learning ends.
func (m *Map) Seal() {
	m.Known = dedupe(m.Known)
}

func dedupe(flat []int32) []int32 {
	type t [3]int32
	ts := make([]t, 0, len(flat)/3)
	for i := 0; i+2 < len(flat); i += 3 {
		ts = append(ts, t{flat[i], flat[i+1], flat[i+2]})
	}
	slices.SortFunc(ts, func(a, b t) int { return slices.Compare(a[:], b[:]) })
	ts = slices.Compact(ts)
	out := make([]int32, 0, len(ts)*3)
	for _, x := range ts {
		out = append(out, x[:]...)
	}
	return out
}

// Add stores the executed blocks of one test of a package; a test never added has no entry and always runs.
func (m *Map) Add(pkg, test string, blocks []Block) {
	if m.Tests[pkg] == nil {
		m.Tests[pkg] = PkgTests{}
	}
	var flat []int32
	for _, b := range blocks {
		if b.Hit {
			flat = append(flat, m.file(b.File), int32(b.Start), int32(b.End))
		}
	}
	m.Tests[pkg][test] = dedupe(flat)
}

// Has reports whether a test has an entry.
func (m *Map) Has(pkg, test string) bool {
	_, ok := m.Tests[pkg][test]
	return ok
}

func overlaps(flat []int32, file int32, s Span) bool {
	for i := 0; i+2 < len(flat); i += 3 {
		if flat[i] == file && int(flat[i+1]) <= s.End && int(flat[i+2]) >= s.Start {
			return true
		}
	}
	return false
}

// Measured reports whether every span overlaps a block the instrumented packages hold, so a test that ran none of
// the span's blocks really did not run the code.
func (m *Map) Measured(spans []Span) bool {
	m.index()
	for _, s := range spans {
		i, ok := m.idx[s.File]
		if !ok || !overlaps(m.Known, i, s) {
			return false
		}
	}
	return len(spans) > 0
}

// Narrow keeps, of tests, those without an entry and those that executed a block overlapping one of the spans.
func (m *Map) Narrow(pkg string, tests []string, spans []Span) []string {
	m.index()
	files := make([]int32, len(spans))
	for i, s := range spans {
		f, ok := m.idx[s.File]
		if !ok {
			f = -1
		}
		files[i] = f
	}
	var keep []string
	for _, t := range tests {
		flat, ok := m.Tests[pkg][t]
		if !ok {
			keep = append(keep, t)
			continue
		}
		for i, s := range spans {
			if files[i] >= 0 && overlaps(flat, files[i], s) {
				keep = append(keep, t)
				break
			}
		}
	}
	return keep
}

// Save writes the map, gzipped, atomically.
func (m *Map) Save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "covmap-*")
	if err != nil {
		return err
	}
	zw := gzip.NewWriter(tmp)
	err = json.NewEncoder(zw).Encode(m)
	if cerr := zw.Close(); err == nil {
		err = cerr
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
	}
	return err
}

// Load reads a saved map; a missing or damaged file is an error.
func Load(path string) (*Map, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	m := &Map{}
	if err := json.NewDecoder(zr).Decode(m); err != nil {
		return nil, err
	}
	if m.Tests == nil {
		m.Tests = map[string]PkgTests{}
	}
	return m, nil
}

// SkippedShare is the mean, over the named files the instrumented packages hold, of the share of learned tests that
// never executed a block of the file: what a change in one of them is expected to let a selection skip. With no named
// file it is the lower quartile over every file, since edits concentrate in files most tests run.
func (m *Map) SkippedShare(files ...string) float64 {
	m.index()
	total := 0
	hit := map[int32]int{}
	for _, byTest := range m.Tests {
		for _, flat := range byTest {
			total++
			seen := map[int32]bool{}
			for i := 0; i+2 < len(flat); i += 3 {
				seen[flat[i]] = true
			}
			for f := range seen {
				hit[f]++
			}
		}
	}
	known := map[int32]bool{}
	for i := 0; i+2 < len(m.Known); i += 3 {
		known[m.Known[i]] = true
	}
	if total == 0 || len(known) == 0 {
		return 0
	}
	share := func(f int32) float64 { return 1 - float64(hit[f])/float64(total) }
	var named []float64
	for _, name := range files {
		if f, ok := m.idx[name]; ok && known[f] {
			named = append(named, share(f))
		}
	}
	if len(named) > 0 {
		sum := 0.0
		for _, v := range named {
			sum += v
		}
		return sum / float64(len(named))
	}
	shares := make([]float64, 0, len(known))
	for f := range known {
		shares = append(shares, share(f))
	}
	slices.Sort(shares)
	return shares[len(shares)/4]
}
