package load

import (
	"slices"
	"strings"

	"github.com/versatile-sh/vxc/kit/safe"
)

var testMainDeps = []string{"os", "reflect", "testing", "testing/internal/testdeps", "runtime"}

func (l *loader) tests(roots []*Package) []*Package {
	sets := make([][3]*Package, len(roots))
	importers := importersOf(l.pkgs)
	var wg safe.Group
	for i, p := range roots {
		if len(p.TestGoFiles)+len(p.XTestGoFiles) == 0 {
			continue
		}
		wg.Spawn(func() {
			l.sem <- struct{}{}
			defer func() { <-l.sem }()
			pmain, ptest, pxtest := l.testPackages(p, importers)
			sets[i] = [3]*Package{pmain, ptest, pxtest}
		})
	}
	wg.Wait()
	all := slices.Clone(roots)
	for i, set := range sets {
		if set[0] == nil {
			continue
		}
		all = append(all, set[0])
		if set[1] != roots[i] {
			all = append(all, set[1])
		}
		if set[2] != nil {
			all = append(all, set[2])
		}
	}
	rename(order(all))
	return all
}

func (l *loader) testPackages(p *Package, importers map[*Package][]*Package) (pmain, ptest, pxtest *Package) {
	ptest = p
	if len(p.TestGoFiles) > 0 || p.Name == "main" {
		c := *p
		ptest = &c
		ptest.ForTest = p.ImportPath
		ptest.GoFiles = concat(p.GoFiles, p.TestGoFiles)
		ptest.Imports = concat(p.TestImports, p.Imports)
		ptest.Imported = concat(p.testDirect, p.Imported)
		ptest.EmbedFiles = concat(p.EmbedFiles, p.TestEmbedFiles)
		ptest.root = false
	}
	if len(p.XTestGoFiles) > 0 {
		pxtest = &Package{
			Name: p.Name + "_test", ImportPath: p.ImportPath + "_test", Dir: p.Dir, GoFiles: p.XTestGoFiles,
			Imports: slices.Clone(p.XTestImports), ImportMap: p.ImportMap, ForTest: p.ImportPath, Module: p.Module, EmbedFiles: p.XTestEmbeds,
		}
		for _, q := range p.xtestDirect {
			if q != p {
				pxtest.Imported = append(pxtest.Imported, q)
			}
		}
		if slices.Contains(p.xtestDirect, p) {
			pxtest.Imported = append(pxtest.Imported, ptest)
		}
	}
	pmain = &Package{Name: "main", ImportPath: p.ImportPath + ".test", Dir: p.Dir, GoFiles: []string{"_testmain.go"}, Module: p.Module}
	pmain.Imports = slices.Clone(testMainDeps[:4])
	for _, dep := range testMainDeps {
		pmain.Imported = append(pmain.Imported, l.pkgs[dep])
	}
	if len(ptest.GoFiles)+len(ptest.CgoFiles) > 0 {
		pmain.Imported = append(pmain.Imported, ptest)
		pmain.Imports = append(pmain.Imports, ptest.ImportPath)
	}
	if pxtest != nil {
		pmain.Imported = append(pmain.Imported, pxtest)
		pmain.Imports = append(pmain.Imports, pxtest.ImportPath)
	}
	slices.Sort(pmain.Imports)
	pmain.Imports = slices.Compact(pmain.Imports)
	cycle := cyclesBack(p, importers)
	if pxtest != nil || cycle {
		recompile(pmain, p, ptest, pxtest)
	}
	if cycle {
		ptest.setErr(errorf("import cycle not allowed in test"))
	}
	return pmain, ptest, pxtest
}

func recompile(pmain, preal, ptest, pxtest *Package) {
	testCopy := map[*Package]*Package{preal: ptest}
	for _, q := range order([]*Package{pmain}) {
		if q == preal {
			continue
		}
		did := q == pmain || q == pxtest || q == ptest
		doSplit := func() {
			if did {
				return
			}
			did = true
			c := *q
			c.ForTest = preal.ImportPath
			c.Imported = slices.Clone(q.Imported)
			c.Imports = slices.Clone(q.Imports)
			c.root = false
			testCopy[q] = &c
			q = &c
		}
		for i, imp := range q.Imported {
			if c := testCopy[imp]; c != nil && c != imp {
				doSplit()
				q.Imported[i] = c
			}
		}
		if q.Name == "main" && q != pmain && q != ptest {
			doSplit()
		}
	}
}

func importersOf(pkgs map[string]*Package) map[*Package][]*Package {
	up := make(map[*Package][]*Package, len(pkgs))
	for _, q := range pkgs {
		for _, d := range q.Imported {
			up[d] = append(up[d], q)
		}
	}
	return up
}

func cyclesBack(p *Package, importers map[*Package][]*Package) bool {
	if slices.Contains(p.testDirect, p) {
		return true
	}
	seen := map[*Package]bool{p: true}
	stack := []*Package{p}
	for len(stack) > 0 {
		q := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, up := range importers[q] {
			if seen[up] {
				continue
			}
			if slices.Contains(p.testDirect, up) {
				return true
			}
			seen[up] = true
			stack = append(stack, up)
		}
	}
	return false
}

func rename(all []*Package) {
	old := map[*Package]string{}
	for _, p := range all {
		if p.ForTest != "" && !strings.HasSuffix(p.ImportPath, "]") {
			old[p] = p.ImportPath
			p.ImportPath += " [" + p.ForTest + ".test]"
		}
	}
	for _, p := range all {
		m := map[string]string{}
		for _, q := range p.Imported {
			if o, ok := old[q]; ok {
				m[o] = q.ImportPath
			}
		}
		for i, imp := range p.Imports {
			if n, ok := m[imp]; ok {
				p.Imports[i] = n
			}
		}
	}
}

func concat[T any](a, b []T) []T {
	out := make([]T, 0, len(a)+len(b))
	return append(append(out, a...), b...)
}

func order(roots []*Package) []*Package {
	seen := map[*Package]bool{}
	var out []*Package
	var visit func(p *Package)
	visit = func(p *Package) {
		if seen[p] {
			return
		}
		seen[p] = true
		for _, d := range p.Imported {
			visit(d)
		}
		out = append(out, p)
	}
	for _, r := range roots {
		visit(r)
	}
	return out
}

func cycles(roots []*Package) {
	const (
		active = 1
		done   = 2
	)
	state := map[*Package]int{}
	var visit func(p *Package)
	visit = func(p *Package) {
		state[p] = active
		for _, d := range p.Imported {
			switch state[d] {
			case active:
				d.setErr(errorf("import cycle not allowed: %s imports %s", p.ImportPath, d.ImportPath))
			case 0:
				visit(d)
			}
		}
		state[p] = done
	}
	for _, r := range roots {
		if state[r] == 0 {
			visit(r)
		}
	}
}

func collisions(pkgs map[string]*Package) {
	fold := map[string]string{}
	paths := make([]string, 0, len(pkgs))
	for p := range pkgs {
		paths = append(paths, p)
	}
	slices.Sort(paths)
	for _, p := range paths {
		f := strings.ToLower(p)
		if other, ok := fold[f]; ok {
			pkgs[p].setErr(errorf("case-insensitive import collision: %q and %q", p, other))
			continue
		}
		fold[f] = p
	}
}

func programs(pkgs map[string]*Package) {
	for _, p := range pkgs {
		for _, q := range p.Imported {
			if q.Name == "main" && q.Dir != p.Dir {
				p.setErr(errorf("import %q is a program, not an importable package", q.ImportPath))
			}
		}
	}
}
