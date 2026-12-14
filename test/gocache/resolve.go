package gocache

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
)

func (r *Resolver) prehash(pkgs []*Package) {
	work := make(chan string)
	var wg sync.WaitGroup
	for range runtime.GOMAXPROCS(0) {
		wg.Go(func() {
			for path := range work {
				_, _ = r.files.sum(path)
			}
		})
	}
	for _, p := range pkgs {
		for _, f := range p.inputFiles() {
			work <- filepath.Join(p.Dir, f)
		}
	}
	close(work)
	wg.Wait()
}

// Resolve looks every package up bottom-up; a miss makes its dependents miss.
func (r *Resolver) Resolve(ctx context.Context, pkgs []*Package) map[string]*Result {
	if r.HashCache != "" {
		_ = r.files.load(r.HashCache)
	}
	r.prehash(pkgs)
	if r.HashCache != "" {
		_ = r.files.save(r.HashCache)
	}
	byID := make(map[string]*Package, len(pkgs))
	for _, p := range pkgs {
		byID[p.ID] = p
	}
	out := make(map[string]*Result, len(pkgs))
	var visit func(id string) *Result
	visit = func(id string) *Result {
		if res, ok := out[id]; ok {
			return res
		}
		p := byID[id]
		res := &Result{}
		out[id] = res
		if p == nil {
			res.Reason, res.Detail = ReasonUnsupport, "package not in graph"
			return res
		}
		if p.Generated {
			res.Reason, res.Detail = ReasonUnsupport, "generated test main"
			return res
		}
		if p.ImportPath == "unsafe" {
			res.Hit = true
			return res
		}
		deps := make([]string, 0, len(p.Imports))
		for _, d := range p.depPaths() {
			dr := visit(d)
			if !dr.Hit {
				res.Reason, res.Detail = ReasonDep, d
				return res
			}
			deps = append(deps, dr.BuildID)
		}
		r.lookup(ctx, p, deps, res)
		return res
	}
	for _, p := range pkgs {
		visit(p.ID)
	}
	return out
}

func (r *Resolver) lookup(ctx context.Context, p *Package, deps []string, res *Result) {
	id, trace, err := r.actionID(ctx, p, deps)
	res.Preimage = trace
	if err != nil {
		res.Reason, res.Detail = ReasonUnsupport, err.Error()
		if errors.Is(err, errSource) {
			res.Reason = ReasonSourceRead
		}
		return
	}
	res.ActionID = id
	e, err := r.Cache.Get(id)
	if err != nil {
		res.Reason, res.Detail = ReasonNoEntry, err.Error()
		return
	}
	file := r.Cache.OutputFile(e.OutputID)
	st, err := os.Stat(file)
	if err != nil || st.Size() != e.Size {
		res.Reason, res.Detail = ReasonBadOutput, file
		return
	}
	bid, err := readBuildID(file)
	if err != nil {
		res.Reason, res.Detail = ReasonNoBuildID, err.Error()
		return
	}
	if want := hashToString(id) + buildIDSeparator; len(bid) < len(want) || bid[:len(want)] != want {
		res.Reason, res.Detail = ReasonNoBuildID, fmt.Sprintf("build id %q does not start with the action id", bid)
		return
	}
	res.Hit, res.BuildID, res.File = true, bid, file
}

// Store seals a freshly compiled object with its content build ID and writes it to GOCACHE.
func (r *Resolver) Store(ctx context.Context, p *Package, deps []string, compiled string) (*Result, error) {
	id, trace, err := r.actionID(ctx, p, deps)
	if err != nil {
		return nil, err
	}
	want := hashToString(id) + buildIDSeparator + hashToString(id)
	f, err := os.Open(compiled)
	if err != nil {
		return nil, err
	}
	matches, sum, err := findAndHash(f, want)
	f.Close()
	if err != nil {
		return nil, err
	}
	final := hashToString(id) + buildIDSeparator + hashToString(sum)
	if len(matches) == 0 {
		return nil, fmt.Errorf("gocache: %s carries no build id %q", compiled, want)
	}
	w, err := os.OpenFile(compiled, os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	err = rewriteBuildID(w, matches, final)
	if cerr := w.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return nil, err
	}
	e, err := r.Cache.Put(id, compiled)
	if err != nil {
		return nil, err
	}
	empty := filepath.Join(os.TempDir(), fmt.Sprintf(".gocache-empty-%d", os.Getpid()))
	if err := os.WriteFile(empty, nil, 0o600); err == nil {
		_, _ = r.Cache.Put(subkey(id, "stdout"), empty)
		_ = os.Remove(empty)
	}
	return &Result{ActionID: id, BuildID: final, File: r.Cache.OutputFile(e.OutputID), Hit: true, Preimage: trace}, nil
}

// ActionString returns the action ID in go build ID encoding.
func (id Result) ActionString() string { return hashToString(id.ActionID) }

func subkey(parent [hashSize]byte, desc string) [hashSize]byte {
	h := sha256.New()
	h.Write([]byte("subkey:"))
	h.Write(parent[:])
	h.Write([]byte(desc))
	var out [hashSize]byte
	h.Sum(out[:0])
	return out
}

// Lookup resolves one package from the final build IDs of its dependencies, in depPaths order without "C".
// A miss still carries ActionID, so the caller can compile with -buildid and call Store.
func (r *Resolver) Lookup(ctx context.Context, p *Package, depBuildIDs []string) *Result {
	res := &Result{}
	switch {
	case p.ImportPath == "unsafe":
		res.Hit = true
	case p.Generated:
		res.Reason, res.Detail = ReasonUnsupport, "generated test main"
	case len(depBuildIDs) != len(p.depPaths()):
		res.Reason, res.Detail = ReasonUnsupport, "dependency build IDs do not match the imports"
	default:
		r.lookup(ctx, p, depBuildIDs, res)
	}
	return res
}
