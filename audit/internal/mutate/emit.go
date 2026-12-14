package mutate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/versatile-sh/vxc/audit/internal/engine"
	"github.com/versatile-sh/vxc/audit/internal/golist"
	"github.com/versatile-sh/vxc/audit/report"
)

// EmitName is the file name under Options.EmitDir that holds the standalone mutated source of the mutant with this key.
func EmitName(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:8]) + ".go"
}

func emitMutants(ctx context.Context, opts Options, pkgs []golist.Package, out *report.Mutation) error {
	byPath := map[string]golist.Package{}
	for _, p := range pkgs {
		byPath[p.ImportPath] = p
	}
	fset, imp := oracleImporter(ctx, opts, pkgs)
	typedByPkg := map[string]*engine.Typed{}
	if err := os.MkdirAll(opts.EmitDir, 0o755); err != nil {
		return err
	}
	for _, m := range out.Mutants {
		pkg, ok := byPath[m.Package]
		if !ok {
			continue
		}
		o := oracleRun{fset: fset, imp: imp, opts: opts, pkg: pkg, byPath: byPath}
		typed, ok := typedByPkg[m.Package]
		if !ok {
			var err error
			if typed, err = o.typedPackage(); err != nil {
				continue
			}
			typedByPkg[m.Package] = typed
		}
		name := filepath.Base(m.File)
		src, err := os.ReadFile(filepath.Join(pkg.Dir, name))
		if err != nil {
			continue
		}
		var mutated []byte
		if strings.HasPrefix(m.Function, "const ") {
			mutated = constMutant(typed, opts.ops, pkg.ImportPath, name, src, m)
		} else {
			mutated, err = realMutant(typed, opts.ops, name, src, m, false)
			if err != nil {
				continue
			}
		}
		if mutated == nil {
			continue
		}
		if err := engine.WriteFile(filepath.Join(opts.EmitDir, EmitName(m.Key)), mutated); err != nil {
			return err
		}
	}
	return nil
}

func constMutant(typed *engine.Typed, ops engine.OpSet, importPath, name string, src []byte, m report.Mutant) []byte {
	file := typed.Files[name]
	if file == nil {
		return nil
	}
	sites := engine.ConstNumbers(typed.Fset, src, file, name, typed, ops)
	if ops[engine.Arith] || ops[engine.ArithFlip] {
		sites = append(sites, engine.ConstArith(typed.Fset, src, file, typed)...)
	}
	for _, s := range sites {
		if constKey(importPath, name, s) == m.Key {
			return applyReal(src, s.Real)
		}
	}
	return nil
}

func constKey(importPath, name string, s engine.Site) string {
	return digestOf(importPath, name, "const", s.Operator, s.Original, s.Replacement, strconv.Itoa(s.Start))[:16]
}
