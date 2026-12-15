package typed

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"go/token"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/versatile-sh/vxc/kit/cache"
	"github.com/versatile-sh/vxc/kit/port"
	"github.com/versatile-sh/vxc/lint/rule"
)

func runMemoKey(env Env, pkgs []*Package, opts Options) (cache.Key, bool) {
	var b bytes.Buffer
	write(&b, schema, "run", opts.Version, opts.Settings, env.GoVersion, env.GOOS, env.GOARCH, env.CgoEnabled, env.GoFlags, env.Experiment,
		env.GOROOT, env.ModCache, env.GoMod, env.GoWork, strings.Join(env.Tags, ","), opts.Dir, fmt.Sprintf("%+v", opts.Levers))
	if opts.rootSalt != "" {
		write(&b, opts.rootSalt)
	}
	write(&b, opts.Patterns...)
	for _, a := range opts.Analyzers {
		write(&b, a.Name, rule.VersionOf(a.Name))
	}
	g := &graph{env: env}
	confs := newConfDigests(opts.Staticcheck == nil)
	for _, p := range pkgs {
		if skipPackage(p) {
			continue
		}
		immutable := p.Standard || env.ModCache != "" && strings.HasPrefix(p.Dir, env.ModCache+string(filepath.Separator)) && p.Module != nil && p.Module.Version != ""
		if p.Error != nil || !immutable && (len(p.CgoFiles) > 0 || len(p.Sums) != len(p.GoFiles)) {
			return cache.Key{}, false
		}
		write(&b, p.ID, p.Name, p.Dir, p.ForTest, fmt.Sprint(p.DepOnly, p.Standard))
		conf := confs.of(p.Dir)
		b.Write(conf[:])
		write(&b, p.GoFiles...)
		write(&b, p.CgoFiles...)
		write(&b, p.Imports...)
		for _, k := range slices.Sorted(maps.Keys(p.ImportMap)) {
			write(&b, k, p.ImportMap[k])
		}
		if m := p.Module; m != nil {
			write(&b, m.Path, m.Version, m.Dir, m.GoVersion, fmt.Sprint(m.Main))
			if r := m.Replace; r != nil {
				write(&b, r.Path, r.Version, r.Dir)
			}
		}
		for _, s := range p.Sums {
			b.Write(s[:])
		}
		(&node{pkg: p, g: g}).writeUnbuilt(&b)
	}
	return sha256.Sum256(b.Bytes()), true
}

const (
	memoFlagFixesSaved = 1 << iota
	memoFlagHasFixes
)

func saveMemo(s cache.Store, k cache.Key, r Result, withFixes bool) error {
	enc := acquireEncoder()
	defer releaseEncoder(enc)
	hasFixes := withFixes && len(r.Fixes) > 0
	if hasFixes {
		encodeFindingFixes(enc, r.Fixes)
		enc.num(len(r.PkgNames))
		for _, dir := range slices.Sorted(maps.Keys(r.PkgNames)) {
			enc.str(dir)
			encodeStringMap(enc, r.PkgNames[dir])
		}
		encodeFileHashes(enc, r.FileHashes)
		raw, err := enc.bytes()
		if err != nil {
			return err
		}
		if err := s.Put(part(k, "run-fixes"), raw); err != nil {
			return err
		}
		enc.reset()
	}
	flags := 0
	if withFixes {
		flags |= memoFlagFixesSaved
	}
	if hasFixes {
		flags |= memoFlagHasFixes
	}
	st := r.Stats
	enc.num(flags).num(st.Packages).num(st.Roots).num(st.Prefilter).num(st.DepErrors).num(len(r.Findings))
	for _, f := range r.Findings {
		enc.str(f.Pos.Filename).num(f.Pos.Line).num(f.Pos.Column).num(f.Pos.Offset).str(f.Rule).str(f.Message).str(f.Main.Filename).num(f.Main.Line).num(f.Main.Column).num(f.Nth).num(f.Seq).num(f.Lines.From).num(f.Lines.To)
	}
	raw, err := enc.bytes()
	if err != nil {
		return err
	}
	return s.Put(part(k, "run"), raw)
}

func loadMemo(s cache.Store, k cache.Key, wantFixes bool) (Result, bool) {
	raw, ok, err := s.Get(part(k, "run"))
	if err != nil || !ok {
		return Result{}, false
	}
	d := &decoder{b: raw}
	flags := d.num()
	var r Result
	r.Stats.Packages, r.Stats.Roots, r.Stats.Prefilter, r.Stats.DepErrors = d.num(), d.num(), d.num(), d.num()
	n := d.num()
	if d.bad || n > len(d.b) {
		return Result{}, false
	}
	r.Stats.Hits = r.Stats.Packages
	r.Findings = make([]port.Finding, n)
	for i := range r.Findings {
		f := &r.Findings[i]
		f.Pos = token.Position{Filename: d.str(), Line: d.num(), Column: d.num(), Offset: d.num()}
		f.Rule, f.Message = d.str(), d.str()
		f.Main = token.Position{Filename: d.str(), Line: d.num(), Column: d.num()}
		f.Nth, f.Seq = d.num(), d.num()
		f.Lines = port.LineRange{From: d.num(), To: d.num()}
	}
	if d.bad || len(d.b) != 0 {
		return Result{}, false
	}
	if !wantFixes {
		return r, true
	}
	if flags&memoFlagFixesSaved == 0 {
		return Result{}, false
	}
	if flags&memoFlagHasFixes == 0 {
		return r, true
	}
	fraw, ok, err := s.Get(part(k, "run-fixes"))
	if err != nil || !ok {
		return Result{}, false
	}
	fd := &decoder{b: fraw}
	r.Fixes = decodeFindingFixes(fd)
	np := fd.num()
	if fd.bad || np > len(fd.b)/2 {
		return Result{}, false
	}
	if np > 0 {
		r.PkgNames = make(map[string]map[string]string, np)
		for range np {
			dir := fd.str()
			inner := decodeStringMap(fd)
			if fd.bad {
				return Result{}, false
			}
			r.PkgNames[dir] = inner
		}
	}
	r.FileHashes = decodeFileHashes(fd)
	return r, !fd.bad && len(fd.b) == 0
}
