// Package compat renders a vxaudit mutation run in the output formats and exit codes of gremlins, Gorgon and go-mutesting.
package compat

import (
	"sort"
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
}

func (r *Run) count(s Status) int {
	n := 0
	for _, m := range r.Mutants {
		if m.Status == s {
			n++
		}
	}
	return n
}

func sortByPosition(ms []Mutant, typeRank func(Mutant) int) {
	sort.SliceStable(ms, func(i, j int) bool {
		a, b := ms[i], ms[j]
		switch {
		case a.File != b.File:
			return a.File < b.File
		case a.Line != b.Line:
			return a.Line < b.Line
		case a.Column != b.Column:
			return a.Column < b.Column
		}
		return typeRank(a) < typeRank(b)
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
