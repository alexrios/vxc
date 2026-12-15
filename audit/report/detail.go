package report

import (
	"fmt"
	"io"
	"path"
	"path/filepath"
	"strings"
)

// Detail levels accepted by RenderOptions.Detail.
const (
	DetailSummary = "summary"
	DetailNormal  = "normal"
	DetailFull    = "full"
)

// RenderOptions sets how much a renderer writes: Detail is summary, normal or full ("" is normal); Quiet asks for the one-line score.
type RenderOptions struct {
	Detail string
	Quiet  bool
}

// ParseDetail checks a -detail value and returns it, with the empty value read as normal.
func ParseDetail(s string) (string, error) {
	switch s {
	case "", DetailNormal:
		return DetailNormal, nil
	case DetailSummary, DetailFull:
		return s, nil
	}
	return "", fmt.Errorf("-detail %q: want summary, normal or full", s)
}

// Apply returns r trimmed to the detail level: summary keeps the score and counts only, normal and full return r unchanged.
func (o RenderOptions) Apply(r *Report) *Report {
	if o.Detail != DetailSummary {
		return r
	}
	out := *r
	out.Patterns = nil
	out.Passes = nil
	out.Findings = nil
	out.Perf = nil
	if r.Mutation != nil {
		m := *r.Mutation
		m.Packages = nil
		m.Mutants = nil
		m.Tests = nil
		m.Candidates = nil
		m.Prune = nil
		m.Oracle = nil
		out.Mutation = &m
	}
	return &out
}

// WriteQuiet writes one line for scripts: the score, killed out of total mutants, and the survived count.
func WriteQuiet(w io.Writer, r *Report) error {
	score := "n/a"
	if r.Mutation != nil {
		score = fmt.Sprintf("%.1f%%", r.Summary.MutationScore*100)
	}
	_, err := fmt.Fprintf(w, "score %s killed %d/%d survived %d\n", score, r.Summary.Killed, r.Summary.Mutants, r.Summary.Survived)
	return err
}

func relPath(root, file string) string {
	if root != "" && file != "" {
		if rel, err := filepath.Rel(root, file); err == nil && !strings.HasPrefix(rel, "..") {
			return filepath.ToSlash(rel)
		}
	}
	return filepath.ToSlash(file)
}

func packageOf(root, pkg, file string) string {
	if pkg != "" {
		return pkg
	}
	dir := path.Dir(relPath(root, file))
	if dir == "." {
		return "(root)"
	}
	return dir
}

func (o RenderOptions) summaryOnly() bool { return o.Detail == DetailSummary }

func (o RenderOptions) listsKilled() bool { return o.Detail == DetailFull }

func killedMutants(r *Report) []Mutant {
	if r.Mutation == nil {
		return nil
	}
	var out []Mutant
	for i := range r.Mutation.Mutants {
		m := &r.Mutation.Mutants[i]
		if m.Status == Killed {
			out = append(out, *m)
		}
	}
	return out
}
