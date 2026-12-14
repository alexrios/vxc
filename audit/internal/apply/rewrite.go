package apply

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/token"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

func rewrite(path string, src []byte, names map[string]bool) (string, bool, map[string]bool, error) {
	kept, refs, err := removeFuncs(src, names)
	if err != nil {
		return "", false, nil, fmt.Errorf("%s: %w", path, err)
	}
	bare, err := importsOnly(kept)
	if err != nil {
		return "", false, nil, fmt.Errorf("%s: %w", path, err)
	}
	if bare {
		return "", true, refs, nil
	}
	kept, err = removeUnusedImports(kept, filepath.Dir(path))
	if err != nil {
		return "", false, nil, fmt.Errorf("%s: %w", path, err)
	}
	return string(kept), false, refs, nil
}

func removeFuncs(src []byte, names map[string]bool) ([]byte, map[string]bool, error) {
	fset, f, err := parseFile(src)
	if err != nil {
		return nil, nil, err
	}
	refs := map[string]bool{}
	var cuts [][2]int
	for _, d := range f.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || fd.Recv != nil || !names[fd.Name.Name] {
			continue
		}
		start := fd.Pos()
		if fd.Doc != nil {
			start = fd.Doc.Pos()
		}
		cuts = append(cuts, [2]int{offset(fset, start), offset(fset, fd.End())})
		collectIdents(fd.Body, refs)
	}
	return applyCuts(src, cuts), refs, nil
}

func collectIdents(n ast.Node, into map[string]bool) {
	if n == nil {
		return
	}
	ast.Inspect(n, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok {
			into[id.Name] = true
		}
		return true
	})
}

func importsOnly(src []byte) (bool, error) {
	_, f, err := parseFile(src)
	if err != nil {
		return false, err
	}
	for _, d := range f.Decls {
		if gd, ok := d.(*ast.GenDecl); !ok || gd.Tok != token.IMPORT {
			return false, nil
		}
	}
	return true, nil
}

func removeUnusedImports(src []byte, dir string) ([]byte, error) {
	fset, f, err := parseFile(src)
	if err != nil {
		return nil, err
	}
	used := qualifiers(f)
	var cuts [][2]int
	for _, d := range f.Decls {
		gd, ok := d.(*ast.GenDecl)
		if !ok || gd.Tok != token.IMPORT {
			continue
		}
		var drop []*ast.ImportSpec
		for _, s := range gd.Specs {
			if spec := s.(*ast.ImportSpec); unusedImport(spec, used, dir) {
				drop = append(drop, spec)
			}
		}
		switch {
		case len(drop) == 0:
		case len(drop) == len(gd.Specs):
			cuts = append(cuts, [2]int{offset(fset, gd.Pos()), offset(fset, gd.End())})
		default:
			for _, spec := range drop {
				cuts = append(cuts, [2]int{offset(fset, spec.Pos()), offset(fset, spec.End())})
			}
		}
	}
	return applyCuts(src, cuts), nil
}

func qualifiers(f *ast.File) map[string]bool {
	used := map[string]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		if se, ok := n.(*ast.SelectorExpr); ok {
			if id, ok := se.X.(*ast.Ident); ok {
				used[id.Name] = true
			}
		}
		return true
	})
	return used
}

func unusedImport(spec *ast.ImportSpec, used map[string]bool, dir string) bool {
	if spec.Name != nil && (spec.Name.Name == "_" || spec.Name.Name == ".") {
		return false
	}
	path, err := strconv.Unquote(spec.Path.Value)
	if err != nil {
		return false
	}
	name := ""
	if spec.Name != nil {
		name = spec.Name.Name
	} else if name, err = packageName(dir, path); err != nil {
		return false
	}
	return !used[name]
}

func packageName(dir, importPath string) (string, error) {
	cmd := exec.Command("go", "list", "-f", "{{.Name}}", importPath)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("resolve package name of %s: %w", importPath, err)
	}
	return strings.TrimSpace(string(out)), nil
}

func applyCuts(src []byte, cuts [][2]int) []byte {
	for _, c := range slices.Backward(cuts) {
		src = cut(src, c[0], c[1])
	}
	return src
}

func cut(src []byte, from, to int) []byte {
	lo, hi := from, to
	if blankSpan(src, lineStart(src, from), from) && blankSpan(src, to, lineEnd(src, to)) {
		lo, hi = lineStart(src, from), lineEnd(src, to)
		if blankSpan(src, hi, lineEnd(src, hi)) {
			hi = lineEnd(src, hi)
		}
	}
	keep := bytes.Repeat([]byte("\n"), bytes.Count(src[lo:hi], []byte("\n")))
	out := append(slices.Clone(src[:lo]), keep...)
	return append(out, src[hi:]...)
}

func lineStart(src []byte, i int) int {
	j := i
	for j > 0 && src[j-1] != '\n' {
		j--
	}
	return j
}

func lineEnd(src []byte, i int) int {
	j := i
	for j < len(src) && src[j] != '\n' {
		j++
	}
	if j < len(src) {
		j++
	}
	return j
}

func blankSpan(src []byte, from, to int) bool {
	for _, c := range src[from:to] {
		if !strings.ContainsRune(" \t\r\n", rune(c)) {
			return false
		}
	}
	return true
}

func offset(fset *token.FileSet, p token.Pos) int {
	return fset.Position(p).Offset
}
