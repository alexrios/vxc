// Package compat renders a vxaudit mutation run in the output formats and exit codes of gremlins, Gorgon and go-mutesting.
package compat

import (
	"slices"
	"strconv"
	"strings"
	"time"
)

// Status is the peer-neutral verdict of one mutant.
type Status int

// The verdicts a peer can print.
const (
	Killed Status = iota + 1
	Lived
	NotCovered
	TimedOut
	NotViable
	Skipped
	Errored
	Runnable
)

// Mutant is one mutant as the renderers need it: position, text and verdict.
type Mutant struct {
	File        string
	Function    string
	Operator    string
	Line        int
	Column      int
	EndLine     int
	EndColumn   int
	Original    string
	Replacement string
	Status      Status
	KilledBy    []string
	Covering    []string
	Error       string
	Wall        time.Duration
	Outside     bool
	ID          string
	Type        string
	Key         string
	Emit        string
}

// Run is a finished mutation run, ready to render.
type Run struct {
	Module        string
	Root          string
	Mutants       []Mutant
	Elapsed       time.Duration
	CoverElapsed  time.Duration
	DryRun        bool
	Interrupted   bool
	Source        func(file string) []byte
	DiffRef       string
	DiffEmpty     bool
	DiffUnmatched []string

	texts map[string]*sourceText
}

func (r *Run) count(s Status) int {
	n := 0
	for i := range r.Mutants {
		if r.Mutants[i].Status == s {
			n++
		}
	}
	return n
}

func sortMutants(ms []Mutant, compare func(a, b *Mutant) int) {
	order := make([]int, len(ms))
	for i := range order {
		order[i] = i
	}
	slices.SortFunc(order, func(i, j int) int {
		if c := compare(&ms[i], &ms[j]); c != 0 {
			return c
		}
		return i - j
	})
	if slices.IsSorted(order) {
		return
	}
	sorted := make([]Mutant, len(ms))
	for i, from := range order {
		sorted[i] = ms[from]
	}
	copy(ms, sorted)
}

func sortByPosition(ms []Mutant, typeRank func(*Mutant) int) {
	sortMutants(ms, func(a, b *Mutant) int {
		if c := strings.Compare(a.File, b.File); c != 0 {
			return c
		}
		if a.Line != b.Line {
			return a.Line - b.Line
		}
		if a.Column != b.Column {
			return a.Column - b.Column
		}
		return typeRank(a) - typeRank(b)
	})
}

func lines(src []byte) []string {
	return strings.Split(string(src), "\n")
}

func plural(n int64, unit string) string {
	if n == 1 {
		return "1 " + unit
	}
	return strconv.FormatInt(n, 10) + " " + unit + "s"
}

type durationUnit struct {
	name string
	span time.Duration
}

var durationUnits = []durationUnit{
	{"year", 365 * 24 * time.Hour},
	{"week", 7 * 24 * time.Hour},
	{"day", 24 * time.Hour},
	{"hour", time.Hour},
	{"minute", time.Minute},
	{"second", time.Second},
	{"millisecond", time.Millisecond},
	{"microsecond", time.Microsecond},
}

// Humanize writes d as its first two non-zero units, such as "670 milliseconds 255 microseconds".
func Humanize(d time.Duration) string {
	var parts []string
	for _, u := range durationUnits {
		n := int64(d / u.span)
		d -= time.Duration(n) * u.span
		if n == 0 {
			continue
		}
		parts = append(parts, plural(n, u.name))
		if len(parts) == 2 {
			break
		}
	}
	if len(parts) == 0 {
		return "0 microseconds"
	}
	return strings.Join(parts, " ")
}
