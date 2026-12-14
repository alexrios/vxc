package replay

import (
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/versatile-sh/vxc/audit/report"
)

type fnRef struct {
	File string
	Func string
}

func changedFunctions(ctx context.Context, w work) (map[fnRef]string, error) {
	ranges, err := changedLines(ctx, w.repo, w.parent, w.c.SHA, w.goCode)
	if err != nil {
		return nil, err
	}
	out := map[fnRef]string{}
	for file, rs := range ranges {
		rel, ok := inModule(w.repo.prefix, file)
		if !ok {
			continue
		}
		src, err := os.ReadFile(filepath.Join(w.goDir, filepath.FromSlash(rel)))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", rel, err)
		}
		names, err := changedFuncs(rel, src, rs)
		if err != nil {
			return nil, err
		}
		for _, n := range names {
			out[fnRef{File: rel, Func: normFunc(n)}] = rel + ":" + n
		}
	}
	return out, nil
}

func flaggedFunctions(mutants []report.Mutant, changed map[fnRef]string) []string {
	var out []string
	for _, m := range mutants {
		if m.Status != report.Survived {
			continue
		}
		if name, ok := changed[fnRef{File: m.File, Func: normFunc(m.Function)}]; ok {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func changedFuncs(file string, src []byte, ranges []lineRange) ([]string, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, file, src, parser.SkipObjectResolution)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", file, err)
	}
	var names []string
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok {
			continue
		}
		start, end := fset.Position(fn.Pos()).Line, fset.Position(fn.End()).Line
		if touches(ranges, start, end) {
			names = append(names, declName(fn))
		}
	}
	return names, nil
}

func touches(ranges []lineRange, start, end int) bool {
	for _, r := range ranges {
		if r.Start <= end && start <= r.End {
			return true
		}
	}
	return false
}

func declName(fn *ast.FuncDecl) string {
	if fn.Recv == nil || len(fn.Recv.List) == 0 {
		return fn.Name.Name
	}
	return recvName(fn.Recv.List[0].Type) + "." + fn.Name.Name
}

func recvName(e ast.Expr) string {
	switch t := e.(type) {
	case *ast.StarExpr:
		return recvName(t.X)
	case *ast.ParenExpr:
		return recvName(t.X)
	case *ast.IndexExpr:
		return recvName(t.X)
	case *ast.IndexListExpr:
		return recvName(t.X)
	case *ast.Ident:
		return t.Name
	}
	return "?"
}

func normFunc(s string) string {
	var b strings.Builder
	depth := 0
	for _, r := range s {
		switch {
		case r == '[':
			depth++
		case r == ']':
			depth--
		case depth == 0 && r != '(' && r != ')' && r != '*':
			b.WriteRune(r)
		}
	}
	return b.String()
}
