package mutate

import (
	"context"
	"go/token"
	"go/types"
	"os"
	"path/filepath"

	"github.com/versatile-sh/vxc/audit/internal/engine"
	"github.com/versatile-sh/vxc/audit/internal/golist"
	"github.com/versatile-sh/vxc/audit/report"
)

func verifyStandalone(ctx context.Context, opts Options, pkgs []golist.Package, out *report.Mutation) {
	byPath := map[string]golist.Package{}
	for _, p := range pkgs {
		byPath[p.ImportPath] = p
	}
	fset, imp := oracleImporter(ctx, opts, pkgs)
	type base struct {
		typed *engine.Typed
		srcs  map[string][]byte
		known map[string]int
	}
	bases := map[string]*base{}
	for i := range out.Mutants {
		m := &out.Mutants[i]
		if m.Status != report.Survived && m.Status != report.NotCovered && m.Status != report.Killed {
			continue
		}
		pkg, ok := byPath[m.Package]
		if !ok {
			continue
		}
		o := oracleRun{fset: fset, imp: imp, opts: opts, pkg: pkg, byPath: byPath}
		b, ok := bases[m.Package]
		if !ok {
			b = &base{srcs: map[string][]byte{}}
			for _, name := range pkg.GoFiles {
				src, err := os.ReadFile(filepath.Join(pkg.Dir, name))
				if err != nil {
					b.srcs = nil
					break
				}
				b.srcs[name] = src
			}
			if b.srcs != nil {
				if typed, err := o.typedPackage(); err == nil {
					b.typed = typed
					msgs := make([]string, len(typed.Issues))
					for j, is := range typed.Issues {
						msgs[j] = is.Msg
					}
					b.known = countMessages(msgs)
				}
			}
			bases[m.Package] = b
		}
		if b.typed == nil {
			continue
		}
		name := filepath.Base(m.File)
		mutated, err := realMutant(b.typed, opts.ops, name, b.srcs[name], *m, false)
		if err != nil {
			continue
		}
		if breaksCompile(fset, imp, pkg.Name, b.srcs, name, mutated, b.known) {
			m.Status = report.CompileError
		}
	}
}

func breaksCompile(fset *token.FileSet, imp types.Importer, pkgName string, srcs map[string][]byte, name string, mutated []byte, known map[string]int) bool {
	with := map[string][]byte{}
	for k, v := range srcs {
		with[k] = v
	}
	with[name] = mutated
	var check *engine.Typed
	var err error
	if imp != nil {
		check, err = engine.TypeCheckWith(fset, imp, pkgName, with)
	} else {
		check, err = engine.TypeCheck(pkgName, with)
	}
	return err == nil && len(newIssues(check.Issues, known)) > 0
}
