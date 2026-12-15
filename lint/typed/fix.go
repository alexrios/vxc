package typed

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/kit/port"
)

type fixSidecar struct {
	Fixes      []port.FindingFix
	PkgNames   map[string]string
	FileHashes map[string][32]byte
}

func (n *node) fixable() bool {
	if n.pkg.Standard || n.immutable() || n.vendored() || n.pkg.Module == nil || !n.pkg.Module.Main {
		return false
	}
	for _, root := range n.g.vendorDirs {
		if strings.HasPrefix(n.pkg.Dir, root) {
			return false
		}
	}
	return true
}

func (n *node) collectFixes() bool {
	return (n.g.opts.CollectFixes || n.store() != nil) && n.mode == modeFull && n.fixable()
}

type fixCollector struct {
	n         *node
	fset      *token.FileSet
	generated map[*token.File]bool
	allowed   map[string]bool
}

func newFixCollector(n *node, fset *token.FileSet, syntax []*ast.File) *fixCollector {
	gen := make(map[*token.File]bool, len(syntax))
	for _, f := range syntax {
		if tf := fset.File(f.FileStart); tf != nil {
			gen[tf] = ast.IsGenerated(f)
		}
	}
	dir := filepath.Clean(n.pkg.Dir)
	files := n.files()
	allowed := make(map[string]bool, len(files))
	for _, f := range files {
		clean := filepath.Clean(f)
		if filepath.Dir(clean) == dir && filepath.Ext(clean) == ".go" {
			allowed[clean] = true
		}
	}
	return &fixCollector{n: n, fset: fset, generated: gen, allowed: allowed}
}

func validateFixes(fset *token.FileSet, fixes []analysis.SuggestedFix) ([]analysis.SuggestedFix, bool) {
	if len(fixes) == 0 {
		return nil, true
	}
	msgs := make(map[string]bool, len(fixes))
	out := make([]analysis.SuggestedFix, len(fixes))
	for i, fix := range fixes {
		if msgs[fix.Message] {
			return nil, false
		}
		msgs[fix.Message] = true
		edits, ok := validateFixEdits(fset, fix.TextEdits)
		if !ok {
			return nil, false
		}
		out[i] = analysis.SuggestedFix{Message: fix.Message, TextEdits: edits}
	}
	return out, true
}

func validateFixEdits(fset *token.FileSet, raw []analysis.TextEdit) ([]analysis.TextEdit, bool) {
	edits := slices.Clone(raw)
	slices.SortStableFunc(edits, func(x, y analysis.TextEdit) int {
		if c := cmp.Compare(x.Pos, y.Pos); c != 0 {
			return c
		}
		return cmp.Compare(x.End, y.End)
	})
	var prev *analysis.TextEdit
	for i := range edits {
		edit := &edits[i]
		start := edit.Pos
		file := fset.File(start)
		if file == nil {
			return nil, false
		}
		fileEnd := token.Pos(file.Base() + file.Size())
		if end := edit.End; end.IsValid() {
			if end < start {
				return nil, false
			}
			endFile := fset.File(end)
			if endFile != file && end < fileEnd+10 {
				edit.End = fileEnd
			} else if endFile == nil || endFile != file {
				return nil, false
			}
		} else {
			edit.End = start
		}
		if edit.End > fileEnd {
			return nil, false
		}
		if prev != nil && edit.Pos < prev.End {
			return nil, false
		}
		prev = edit
	}
	return edits, true
}

func (c *fixCollector) collect(fixes []analysis.SuggestedFix) []port.SuggestedFix {
	valid, ok := validateFixes(c.fset, fixes)
	if !ok || len(valid) == 0 {
		return nil
	}
	var out []port.SuggestedFix
	for _, fix := range valid {
		if len(fix.TextEdits) == 0 {
			continue
		}
		edits := make([]port.TextEdit, 0, len(fix.TextEdits))
		keep := true
		for _, edit := range fix.TextEdits {
			file := c.fset.File(edit.Pos)
			if file == nil || c.generated[file] {
				keep = false
				break
			}
			physStart := c.fset.PositionFor(edit.Pos, false)
			physEnd := c.fset.PositionFor(edit.End, false)
			if physStart.Filename == "" || physStart.Filename != physEnd.Filename {
				keep = false
				break
			}
			clean := filepath.Clean(physStart.Filename)
			ep := goPosition(c.fset, edit.Pos)
			if clean != filepath.Clean(c.n.sourcePath(ep.Filename)) || !c.allowed[clean] {
				keep = false
				break
			}
			if physStart.Offset < 0 || physEnd.Offset < physStart.Offset {
				keep = false
				break
			}
			var text []byte
			if len(edit.NewText) > 0 {
				text = bytes.Clone(edit.NewText)
			}
			edits = append(edits, port.TextEdit{File: clean, Start: physStart.Offset, End: physEnd.Offset, NewText: text})
		}
		if keep {
			out = append(out, port.SuggestedFix{Message: fix.Message, Edits: edits})
		}
	}
	return out
}

func collectPkgNames(pkg *types.Package, n *node) map[string]string {
	names := make(map[string]string)
	var visitPkg func(*types.Package)
	visitPkg = func(p *types.Package) {
		if p == nil || names[p.Path()] != "" {
			return
		}
		if p.Name() != "" {
			names[p.Path()] = p.Name()
		}
		for _, imp := range p.Imports() {
			visitPkg(imp)
		}
	}
	if pkg != nil {
		for _, imp := range pkg.Imports() {
			visitPkg(imp)
		}
	}
	seen := make(map[*node]bool)
	var visitNode func(*node)
	visitNode = func(d *node) {
		if seen[d] {
			return
		}
		seen[d] = true
		if d.pkg.Name != "" && names[d.pkg.Path()] == "" {
			names[d.pkg.Path()] = d.pkg.Name
		}
		for _, sub := range d.deps {
			visitNode(sub)
		}
	}
	for _, d := range n.deps {
		visitNode(d)
	}
	if len(names) == 0 {
		return nil
	}
	return names
}

func collectFileHashes(files []string, srcs [][]byte, fixes []port.FindingFix) map[string][32]byte {
	if len(fixes) == 0 {
		return nil
	}
	byPath := make(map[string][]byte, len(files))
	for i, f := range files {
		if i < len(srcs) && srcs[i] != nil {
			byPath[filepath.Clean(f)] = srcs[i]
		}
	}
	hashes := make(map[string][32]byte)
	for _, ff := range fixes {
		for _, sf := range ff.Fixes {
			for _, ed := range sf.Edits {
				if _, ok := hashes[ed.File]; ok {
					continue
				}
				if src, ok := byPath[filepath.Clean(ed.File)]; ok {
					hashes[ed.File] = sha256.Sum256(src)
				}
			}
		}
	}
	if len(hashes) == 0 {
		return nil
	}
	return hashes
}

func encodeFixes(s fixSidecar) ([]byte, error) {
	e := &encoder{}
	encodeFindingFixes(e, s.Fixes)
	encodeStringMap(e, s.PkgNames)
	encodeFileHashes(e, s.FileHashes)
	return e.bytes()
}

func decodeFixes(raw []byte) (fixSidecar, bool) {
	d := &decoder{b: raw}
	s := fixSidecar{
		Fixes:      decodeFindingFixes(d),
		PkgNames:   decodeStringMap(d),
		FileHashes: decodeFileHashes(d),
	}
	return s, !d.bad && len(d.b) == 0
}

func encodeFindingFixes(e *encoder, fixes []port.FindingFix) {
	e.num(len(fixes))
	for _, ff := range fixes {
		e.num(ff.Finding).num(len(ff.Fixes))
		for _, sf := range ff.Fixes {
			e.str(sf.Message).num(len(sf.Edits))
			for _, ed := range sf.Edits {
				e.str(ed.File).num(ed.Start).num(ed.End).num(len(ed.NewText))
				e.b = append(e.b, ed.NewText...)
			}
		}
	}
}

func decodeFindingFixes(d *decoder) []port.FindingFix {
	n := d.num()
	if d.bad || n == 0 {
		return nil
	}
	if n > len(d.b) {
		d.bad = true
		return nil
	}
	out := make([]port.FindingFix, n)
	for i := range out {
		out[i].Finding = d.num()
		nf := d.num()
		if d.bad || nf > len(d.b) {
			d.bad = true
			return nil
		}
		if nf > 0 {
			out[i].Fixes = make([]port.SuggestedFix, nf)
			for j := range out[i].Fixes {
				sf := &out[i].Fixes[j]
				sf.Message = d.str()
				ne := d.num()
				if d.bad || ne > len(d.b) {
					d.bad = true
					return nil
				}
				if ne > 0 {
					sf.Edits = make([]port.TextEdit, ne)
					for k := range sf.Edits {
						ed := &sf.Edits[k]
						ed.File = d.str()
						ed.Start = d.num()
						ed.End = d.num()
						raw := d.bytes(d.num())
						if len(raw) > 0 {
							ed.NewText = bytes.Clone(raw)
						}
					}
				}
			}
		}
	}
	if d.bad {
		return nil
	}
	return out
}

func encodeStringMap(e *encoder, m map[string]string) {
	e.num(len(m))
	for _, k := range slices.Sorted(maps.Keys(m)) {
		e.str(k).str(m[k])
	}
}

func decodeStringMap(d *decoder) map[string]string {
	n := d.num()
	if d.bad || n == 0 {
		return nil
	}
	if n > len(d.b)/2 {
		d.bad = true
		return nil
	}
	m := make(map[string]string, n)
	for range n {
		k, v := d.str(), d.str()
		if d.bad {
			return nil
		}
		m[k] = v
	}
	return m
}

func encodeFileHashes(e *encoder, m map[string][32]byte) {
	e.num(len(m))
	for _, k := range slices.Sorted(maps.Keys(m)) {
		e.str(k)
		h := m[k]
		e.b = append(e.b, h[:]...)
	}
}

func decodeFileHashes(d *decoder) map[string][32]byte {
	n := d.num()
	if d.bad || n == 0 {
		return nil
	}
	if n > len(d.b)/33 {
		d.bad = true
		return nil
	}
	m := make(map[string][32]byte, n)
	for range n {
		k := d.str()
		h := d.key()
		if d.bad {
			return nil
		}
		m[k] = h
	}
	return m
}
