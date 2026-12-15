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
		env.GOROOT, env.ModCache, env.GoMod, env.GoWork, strings.Join(env.Tags, ","), opts.Dir, fmt.Sprintf("%+v", opts.Levers), fmt.Sprint(opts.CollectFixes))
	if opts.rootSalt != "" {
		write(&b, opts.rootSalt)
	}
	write(&b, opts.Patterns...)
	for _, a := range opts.Analyzers {
		write(&b, a.Name, rule.VersionOf(a.Name))
	}
	confs := newConfDigests(opts.Staticcheck == nil)
	for _, p := range pkgs {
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
	}
	return sha256.Sum256(b.Bytes()), true
}

func saveMemo(s cache.Store, k cache.Key, r Result) error {
	e := &encoder{}
	st := r.Stats
	e.num(st.Packages).num(st.Roots).num(st.Prefilter).num(st.DepErrors).num(len(r.Findings))
	for _, f := range r.Findings {
		e.str(f.Pos.Filename).num(f.Pos.Line).num(f.Pos.Column).num(f.Pos.Offset).str(f.Rule).str(f.Message).str(f.Main.Filename).num(f.Main.Line).num(f.Main.Column).num(f.Nth).num(f.Seq).num(f.Lines.From).num(f.Lines.To)
	}
	encodeFindingFixes(e, r.Fixes)
	e.num(len(r.PkgNames))
	for _, dir := range slices.Sorted(maps.Keys(r.PkgNames)) {
		e.str(dir)
		encodeStringMap(e, r.PkgNames[dir])
	}
	encodeFileHashes(e, r.FileHashes)
	raw, err := e.bytes()
	if err != nil {
		return err
	}
	return s.Put(part(k, "run"), raw)
}

func loadMemo(s cache.Store, k cache.Key) (Result, bool) {
	raw, ok, err := s.Get(part(k, "run"))
	if err != nil || !ok {
		return Result{}, false
	}
	d := &decoder{b: raw}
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
	r.Fixes = decodeFindingFixes(d)
	np := d.num()
	if d.bad || np > len(d.b)/2 {
		return Result{}, false
	}
	if np > 0 {
		r.PkgNames = make(map[string]map[string]string, np)
		for range np {
			dir := d.str()
			inner := decodeStringMap(d)
			if d.bad {
				return Result{}, false
			}
			r.PkgNames[dir] = inner
		}
	}
	r.FileHashes = decodeFileHashes(d)
	return r, !d.bad && len(d.b) == 0
}
