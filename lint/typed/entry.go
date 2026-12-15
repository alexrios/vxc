package typed

import (
	"crypto/sha256"
	"fmt"
	"go/types"
	"slices"
	"strings"

	"github.com/versatile-sh/vxc/kit/cache"
)

type entry struct {
	Out        cache.Key
	Findings   []finding
	Export     []byte
	DepErrors  bool
	Facts      bool
	FixesSaved bool
	HasFixes   bool
}

func part(k cache.Key, name string) cache.Key {
	var buf [len(cache.Key{}) + 16]byte
	if len(name) <= 16 {
		n := copy(buf[:], k[:])
		n += copy(buf[n:], name)
		return sha256.Sum256(buf[:n])
	}
	return sha256.Sum256(append(k[:], name...))
}

func (n *node) store() cache.Store {
	if n.g.opts.DepStore != nil && (n.immutable() || n.vendored()) {
		return n.g.opts.DepStore
	}
	return n.g.opts.Store
}

func (n *node) load() bool {
	s := n.store()
	if s == nil {
		return false
	}
	raw, ok, err := s.Get(n.key)
	if err != nil || !ok {
		return false
	}
	e, ok := decodeEntry(raw)
	if !ok {
		return false
	}
	needFixes := n.g.opts.CollectFixes && n.mode == modeFull && n.fixable()
	if needFixes && !e.FixesSaved {
		return false
	}
	if e.Facts && n.factsMap == nil {
		raw, ok, err := s.Get(part(n.key, "facts"))
		if err != nil || !ok {
			return false
		}
		set, ok := decodeFactSet(raw)
		if !ok {
			return false
		}
		n.loaded = set
	}
	if needFixes && e.HasFixes {
		raw, ok, err := s.Get(part(n.key, "fixes"))
		if err != nil || !ok {
			return false
		}
		fc, ok := decodeFixes(raw)
		if !ok {
			return false
		}
		n.fixes, n.pkgNames, n.fileHashes = fc.Fixes, fc.PkgNames, fc.FileHashes
	}
	if len(e.Export) > 0 {
		n.export = e.Export
	}
	n.out, n.findings, n.depErrors, n.hasFacts, n.fixesSaved, n.hasFixes = e.Out, e.Findings, e.DepErrors, e.Facts, e.FixesSaved, e.HasFixes
	n.hit = true
	return true
}

func (n *node) exportData() []byte {
	if n.hit {
		n.exportOnce.Do(func() {
			if n.export == nil {
				if raw, ok, err := n.store().Get(part(n.key, "export")); err == nil && ok {
					n.export = raw
				}
			}
		})
	}
	return n.export
}

func (n *node) factSet() factSet {
	if n.hit && n.hasFacts {
		return n.loaded
	}
	return n.records
}

func (n *node) save() {
	s := n.store()
	if s == nil || n.g.noSave.Load() || n.uncompiled || n.cut {
		return
	}
	enc := acquireEncoder()
	defer releaseEncoder(enc)
	var err error
	if len(n.export) == 0 {
		err = s.Put(part(n.key, "export"), n.export)
	}
	if err == nil && len(n.records.Heads) > 0 {
		var raw []byte
		if raw, err = n.records.encodeTo(enc); err == nil {
			err = s.Put(part(n.key, "facts"), raw)
		}
		enc.reset()
	}
	fixesSaved := n.collectFixes()
	hasFixes := fixesSaved && len(n.fixes) > 0
	if err == nil && hasFixes {
		var raw []byte
		if raw, err = encodeFixes(fixSidecar{Fixes: n.fixes, PkgNames: n.pkgNames, FileHashes: n.fileHashes}); err == nil {
			err = s.Put(part(n.key, "fixes"), raw)
		}
	}
	if err == nil {
		var raw []byte
		if raw, err = (entry{Out: n.out, Findings: n.findings, Export: n.export, DepErrors: n.depErrors, Facts: len(n.records.Heads) > 0, FixesSaved: fixesSaved, HasFixes: hasFixes}).encodeTo(enc); err == nil {
			err = s.Put(n.key, raw)
		}
	}
	if err != nil {
		e := fmt.Errorf("%s: %w", n.pkg.ID, err)
		n.g.cacheErr.CompareAndSwap(nil, &e)
	}
}

func fingerprint(pkg *types.Package) string {
	qual := func(p *types.Package) string { return p.Path() }
	scope := pkg.Scope()
	names := scope.Names()
	lines := make([]string, 0, len(names)+1)
	lines = append(lines, "package "+pkg.Name())
	for _, name := range names {
		obj := scope.Lookup(name)
		line := types.ObjectString(obj, qual)
		if c, ok := obj.(*types.Const); ok {
			line += " = " + c.Val().ExactString()
		}
		lines = append(lines, line)
		if tn, ok := obj.(*types.TypeName); ok {
			if named, ok := tn.Type().(*types.Named); ok {
				for m := range named.Methods() {
					lines = append(lines, types.ObjectString(m, qual))
				}
			}
		}
	}
	slices.Sort(lines[1:])
	return strings.Join(lines, "\n")
}
