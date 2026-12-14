// Package apply deletes the tests a proven prune removed from the test files that declare them.
// It reports the helpers that the removal left unused and never touches non-test files.
package apply

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/versatile-sh/vxc/audit/report"
)

// Plan is every edit a proven prune implies, the packages they touch and the helpers the removal left unused.
type Plan struct {
	Root    string
	Removed []report.TestRef
	Edits   []Edit
	Dirs    []string
	Unused  []Helper
}

// Edit is the new content of one test file, or its deletion when Delete is set.
type Edit struct {
	Rel    string
	Path   string
	Old    string
	New    string
	Delete bool
}

// Helper is a function a removed test used that no remaining code in its package uses any more.
type Helper struct {
	File string
	Name string
}

// Build computes the edits of a proven prune without writing anything; a prune that is not proven is refused.
func Build(rep *report.Report) (Plan, error) {
	if rep.Mutation == nil || rep.Mutation.Prune == nil {
		return Plan{}, errors.New("report has no mutation prune")
	}
	pr := rep.Mutation.Prune
	if !pr.Proven {
		return Plan{}, errors.New("prune is not proven: refusing to remove tests; run the prune until its kept tests prove every mutant")
	}
	p := Plan{Root: rep.Root, Removed: pr.Removed}
	dirs := make(map[string]string, len(rep.Mutation.Packages))
	for _, pkg := range rep.Mutation.Packages {
		dirs[pkg.Path] = pkg.Dir
	}
	byDir := map[string][]string{}
	for _, r := range pr.Removed {
		dir, ok := dirs[r.Package]
		if !ok {
			return Plan{}, fmt.Errorf("removed test %s: package %s is not in the report", r.Name, r.Package)
		}
		byDir[dir] = append(byDir[dir], r.Name)
	}
	for _, dir := range slices.Sorted(maps.Keys(byDir)) {
		if err := p.planDir(dir, byDir[dir]); err != nil {
			return Plan{}, err
		}
	}
	return p, nil
}

func (p *Plan) planDir(dir string, names []string) error {
	abs := filepath.Join(p.Root, dir)
	files, err := readGoFiles(abs)
	if err != nil {
		return err
	}
	declared, err := declaringFiles(files, names)
	if err != nil {
		return err
	}
	current := maps.Clone(files)
	removed := map[string]bool{}
	var edits []Edit
	for _, path := range slices.Sorted(maps.Keys(declared)) {
		out, deleted, refs, err := rewrite(path, files[path], declared[path])
		if err != nil {
			return err
		}
		maps.Copy(removed, refs)
		if deleted {
			delete(current, path)
		} else {
			current[path] = []byte(out)
		}
		edits = append(edits, Edit{Rel: relTo(p.Root, path), Path: path, Old: string(files[path]), New: out, Delete: deleted})
	}
	unused, err := unusedHelpers(p.Root, current, removed)
	if err != nil {
		return err
	}
	p.Edits = append(p.Edits, edits...)
	p.Unused = append(p.Unused, unused...)
	if len(edits) > 0 {
		p.Dirs = append(p.Dirs, dir)
	}
	return nil
}

// Write applies the plan: it rewrites the edited test files and deletes the ones that held nothing else.
func Write(p Plan) error {
	for _, e := range p.Edits {
		if e.Delete {
			if err := os.Remove(e.Path); err != nil {
				return fmt.Errorf("delete %s: %w", e.Rel, err)
			}
			continue
		}
		if err := os.WriteFile(e.Path, []byte(e.New), 0o644); err != nil {
			return fmt.Errorf("write %s: %w", e.Rel, err)
		}
	}
	return nil
}

// Files lists the paths, relative to the root, of every file the plan changes or deletes.
func (p Plan) Files() []string {
	out := make([]string, 0, len(p.Edits))
	for _, e := range p.Edits {
		out = append(out, e.Rel)
	}
	return out
}

func readGoFiles(dir string) (map[string][]byte, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read package dir %s: %w", dir, err)
	}
	files := map[string][]byte{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		src, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", path, err)
		}
		files[path] = src
	}
	return files, nil
}

func declaringFiles(files map[string][]byte, names []string) (map[string]map[string]bool, error) {
	want := map[string]bool{}
	for _, n := range names {
		want[n] = true
	}
	declared := map[string]map[string]bool{}
	found := map[string]bool{}
	for _, path := range slices.Sorted(maps.Keys(files)) {
		if !strings.HasSuffix(path, "_test.go") {
			continue
		}
		_, f, err := parseFile(files[path])
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", path, err)
		}
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Recv != nil || !want[fd.Name.Name] {
				continue
			}
			if declared[path] == nil {
				declared[path] = map[string]bool{}
			}
			declared[path][fd.Name.Name] = true
			found[fd.Name.Name] = true
		}
	}
	for _, n := range names {
		if !found[n] {
			return nil, fmt.Errorf("removed test %s is not declared in a test file of its package", n)
		}
	}
	return declared, nil
}

func unusedHelpers(root string, files map[string][]byte, removed map[string]bool) ([]Helper, error) {
	var asts []*ast.File
	var paths []string
	for _, path := range slices.Sorted(maps.Keys(files)) {
		_, f, err := parseFile(files[path])
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", path, err)
		}
		asts = append(asts, f)
		paths = append(paths, path)
	}
	refs := countRefs(asts)
	var out []Helper
	for i, f := range asts {
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Recv != nil || isTestName(fd.Name.Name) {
				continue
			}
			if name := fd.Name.Name; removed[name] && refs[name] == 0 {
				out = append(out, Helper{File: relTo(root, paths[i]), Name: name})
			}
		}
	}
	return out, nil
}

func countRefs(files []*ast.File) map[string]int {
	declNames := map[*ast.Ident]bool{}
	for _, f := range files {
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok {
				declNames[fd.Name] = true
			}
		}
	}
	refs := map[string]int{}
	for _, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && !declNames[id] {
				refs[id.Name]++
			}
			return true
		})
	}
	return refs
}

func isTestName(name string) bool {
	for _, prefix := range []string{"Test", "Benchmark", "Fuzz", "Example"} {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}

func parseFile(src []byte) (*token.FileSet, *ast.File, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "", src, parser.ParseComments)
	return fset, f, err
}

func relTo(root, path string) string {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return filepath.ToSlash(path)
	}
	return filepath.ToSlash(rel)
}
