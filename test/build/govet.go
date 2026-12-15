package build

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

// VxlintVet is one vxlint worker whose findings stand in for the vet that go test -c runs.
type VxlintVet struct{ run *vxlintRun }

// VetFailure is the vet report of one vetted package of go test: its import path ("p" or "p_test") and its diagnostics
// as go test prints them, one per entry, without the trailing newline.
type VetFailure struct {
	Target      string
	Diagnostics []string
}

// VxlintFacts names where a vxlint worker keeps and finds its fact cache: Dir locally, Remote shared, Tags the build tags.
type VxlintFacts struct {
	Dir, Remote string
	Tags        []string
}

// StartVxlintVet starts a worker that checks patterns with the analyzers of the vet flags, in dir, with the fact cache of facts.
func StartVxlintVet(ctx context.Context, exe, dir string, env, patterns, flags []string, facts VxlintFacts) *VxlintVet {
	return &VxlintVet{run: startVxlintWith(ctx, exe, dir, env, patterns, vetAnalyzerNames(flags), vxlintFacts{Dir: facts.Dir, Remote: facts.Remote, Tags: facts.Tags})}
}

// Failures waits for the worker and returns the vet failures of p, the package itself first and its external tests
// next, with paths shortened against cwd as go test does. It errors when the worker could not check the packages.
func (v *VxlintVet) Failures(p Package, cwd string) ([]VetFailure, error) {
	if !VxlintVets(p) {
		return nil, fmt.Errorf("%w: vet of files that are not Go", ErrUnsupported)
	}
	if err := v.run.anyBroken(); err != nil {
		return nil, err
	}
	var out []VetFailure
	for _, t := range []struct {
		name           string
		names, ignored []string
	}{
		{p.ImportPath, slices.Concat(p.GoFiles, p.TestGoFiles), ignoredGo(p)},
		{p.ImportPath + "_test", p.XTestGoFiles, nil},
	} {
		if len(t.names) == 0 {
			continue
		}
		files := map[string]bool{}
		for _, f := range abs(p.Dir, slices.Concat(t.names, t.ignored)) {
			files[f] = true
		}
		found, err := v.run.findingsOf(files, nil)
		if err != nil {
			return nil, err
		}
		if len(found) == 0 {
			continue
		}
		f := VetFailure{Target: t.name}
		for _, d := range found {
			f.Diagnostics = append(f.Diagnostics, fmt.Sprintf("%s:%d:%d: %s", shortFile(cwd, p.Dir, d.Pos.Filename), d.Pos.Line, d.Pos.Column, d.Message))
		}
		out = append(out, f)
	}
	return out, nil
}

func shortFile(cwd, dir, file string) string {
	short := dir
	if rel, err := filepath.Rel(cwd, dir); err == nil && len(rel) < len(dir) {
		short = rel
	}
	return short + strings.TrimPrefix(file, dir)
}
