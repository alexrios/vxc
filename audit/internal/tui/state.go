// Package tui is an interactive terminal browser of a vxaudit report: pure state and rendering, with a raw-mode loop on top.
package tui

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/versatile-sh/vxc/audit/report"
)

// Kind names the list a pane shows.
type Kind int

// The lists of the browser, in tab order.
const (
	Findings Kind = iota
	Pseudo
	Removable
	kindCount
)

var kindNames = [kindCount]string{"findings", "pseudo-tested", "removable"}

// String returns the tab label of k.
func (k Kind) String() string {
	return kindNames[k]
}

func (k Kind) next() Kind {
	return (k + 1) % kindCount
}

// Item is one row of a list: what it is, where it sits, the time it saves per run and how to repair it.
type Item struct {
	Kind     Kind
	Title    string
	Location string
	GainMS   int64
	Message  string
	Evidence string
	Prompt   string
	Patch    string
}

// State is the whole browser: the items, the selected list, the cursor, the filter and a one-line notice.
type State struct {
	Header  string
	All     []Item
	Kind    Kind
	Cursor  int
	Filter  string
	Editing bool
	Notice  string
	Done    bool
}

// NewState returns the browser of r with the findings tab selected.
func NewState(r *report.Report) State {
	return State{Header: header(r), All: Items(r)}
}

// Visible returns the items of the selected kind that match the filter, in gain order.
func (s State) Visible() []Item {
	var out []Item
	for _, it := range s.All {
		if it.Kind == s.Kind && matches(it, s.Filter) {
			out = append(out, it)
		}
	}
	return out
}

// Selected returns the item under the cursor and whether there is one.
func (s State) Selected() (Item, bool) {
	vis := s.Visible()
	if len(vis) == 0 {
		return Item{}, false
	}
	return vis[clampCursor(s.Cursor, len(vis))], true
}

// Items lists every problem of r: findings, survived mutants and removable tests, each kind sorted by gain.
func Items(r *report.Report) []Item {
	items := make([]Item, 0, len(r.Findings))
	for _, f := range r.Findings {
		items = append(items, findingItem(f))
	}
	if r.Mutation != nil {
		for _, m := range r.Mutation.Mutants {
			if m.Status == report.Survived {
				items = append(items, pseudoItem(m))
			}
		}
		for _, c := range r.Mutation.Candidates {
			items = append(items, removableItem(c))
		}
	}
	slices.SortStableFunc(items, func(a, b Item) int {
		if a.Kind != b.Kind {
			return int(a.Kind) - int(b.Kind)
		}
		return cmp.Compare(b.GainMS, a.GainMS)
	})
	return items
}

func findingItem(f report.Finding) Item {
	it := Item{Kind: Findings, Title: f.Rule + " " + f.Name, Location: place(f.File, f.Line), Message: f.Message, Evidence: f.Evidence, Prompt: f.Hint}
	if f.Fix != nil {
		it.Prompt, it.Patch = f.Fix.Prompt, f.Fix.Patch
	}
	return it
}

func pseudoItem(m report.Mutant) Item {
	it := Item{
		Kind:     Pseudo,
		Title:    "pseudo " + m.Function,
		Location: place(m.File, m.Line),
		Message:  "survives with its body replaced by zero values; covered by " + coveredBy(m.Covering),
		Prompt:   fmt.Sprintf("assert in a covering test that fails when %s returns zero values", m.Function),
	}
	if m.Fix != nil {
		it.Prompt, it.Patch = m.Fix.Prompt, m.Fix.Patch
	}
	return it
}

func removableItem(c report.DeletionCandidate) Item {
	return Item{
		Kind:     Removable,
		Title:    "remove " + c.Test,
		Location: c.Package,
		GainMS:   c.WallMS,
		Message:  c.Reason,
		Evidence: fmt.Sprintf("kills %d", c.Kills),
		Prompt:   fmt.Sprintf("delete %s or move its unique cases into %s; run %s tests", c.Test, strings.Join(c.Subsumed, ", "), c.Package),
	}
}

func header(r *report.Report) string {
	s := r.Summary
	parts := []string{fmt.Sprintf("vxaudit %d smells", s.Findings)}
	if r.Mutation != nil {
		parts = append(parts, fmt.Sprintf("score %.0f%%", s.MutationScore*100),
			fmt.Sprintf("pseudo %d", s.PseudoTested), fmt.Sprintf("removable %d", s.Candidates))
	}
	return strings.Join(parts, " | ")
}

func matches(it Item, filter string) bool {
	if filter == "" {
		return true
	}
	hay := strings.ToLower(it.Title + " " + it.Location + " " + it.Message)
	return strings.Contains(hay, strings.ToLower(filter))
}

func place(file string, line int) string {
	if line > 0 {
		return fmt.Sprintf("%s:%d", file, line)
	}
	return file
}

func coveredBy(tests []string) string {
	if len(tests) == 0 {
		return "no test"
	}
	return strings.Join(tests, ", ")
}

func clampCursor(c, n int) int {
	return min(max(c, 0), max(n-1, 0))
}
