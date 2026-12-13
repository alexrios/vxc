package reach

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
)

// Fast reports the base-side line spans of a change that is only function bodies of Lib files, decided from the parsed
// changed packages alone: no type-check and no call graph. It is false when anything needs the full analysis.
func Fast(in Input) ([]Span, bool) {
	if len(in.Changes) == 0 || in.Exec || len(in.Wild) > 0 {
		return nil, false
	}
	changed := map[string]bool{}
	for _, c := range in.Changes {
		if c.Kind != Lib {
			return nil, false
		}
		changed[c.Pkg] = true
	}
	var only []Pkg
	for _, p := range in.Pkgs {
		for _, f := range p.Files {
			if selfExec.Match(f.Src) {
				return nil, false
			}
		}
		if changed[p.Path] {
			only = append(only, p)
		}
	}
	in.Pkgs = only
	a := newAnalysis(in)
	a.parseHeads()
	if len(a.flagged) > 0 {
		return nil, false
	}
	a.in.Changes = in.Changes
	d := a.changedSet()
	if !d.bodyOK || len(d.wild) > 0 || d.writes.process || len(d.writes.vars) > 0 || len(a.self) > 0 || len(d.body) == 0 {
		return nil, false
	}
	return d.body, true
}

// TestNames lists the top-level Test, Example and Fuzz functions declared in the given test files.
func TestNames(files []File) []string {
	var out []string
	fset := token.NewFileSet()
	for _, f := range files {
		file, err := parser.ParseFile(fset, f.Name, f.Src, parser.SkipObjectResolution)
		if err != nil {
			return nil
		}
		for _, d := range file.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok && fd.Recv == nil && isTest(fd.Name.Name) && strings.HasSuffix(f.Name, "_test.go") {
				out = append(out, fd.Name.Name)
			}
		}
	}
	return out
}
