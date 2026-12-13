package rules_test

import (
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/kit/port"
	"github.com/versatile-sh/vxc/lint/golang/shallow"
	"github.com/versatile-sh/vxc/lint/rules"
	"github.com/versatile-sh/vxc/lint/rules/clockseam"
	"github.com/versatile-sh/vxc/lint/rules/envroot"
	"github.com/versatile-sh/vxc/lint/rules/forbidcall"
	"github.com/versatile-sh/vxc/lint/rules/hotfmt"
	"github.com/versatile-sh/vxc/lint/rules/hotregexp"
	"github.com/versatile-sh/vxc/lint/rules/silentskip"
	"github.com/versatile-sh/vxc/lint/rules/sliceremove"

	vx "github.com/versatile-sh/vxc/parser/ast"
)

const dotImports = `package x
import (
	. "fmt"
	. "context"
	"os"
	"time"
)
type T struct{ Println int }
func (T) Background() {}
func f(Print int) { Println(); _ = context.Background; _ = Background(); _ = os.Getenv; _ = time.Now() }
var _ = Sprint
func g() { os := 1; _ = os; time := T{}; _ = time.Println }
`

func sources(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{"dot.go": dotImports}
	err := filepath.WalkDir("..", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(p, ".go") && strings.Contains(filepath.ToSlash(p), "/testdata/") {
			b, rerr := os.ReadFile(p)
			if rerr == nil {
				out[p] = string(b)
			}
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestDispatchFindsWhatEachNodeRuleFindsAlone(t *testing.T) {
	var nodeRules []shallow.NodeRule
	for _, r := range rules.Default() {
		if nr, ok := r.(shallow.NodeRule); ok {
			nodeRules = append(nodeRules, nr)
		}
	}
	if len(nodeRules) == 0 {
		t.Fatal("no node rule")
	}
	total := 0
	var d shallow.Dispatch
	for name, src := range sources(t) {
		fset := token.NewFileSet()
		ast, err := parser.ParseFile(fset, name, src, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			continue
		}
		f := port.File{AST: ast, Src: []byte(src), Path: name, PkgPath: "m/pkg", Rel: "pkg", Module: "m"}
		tree := shallow.FromAST(f)
		for _, nr := range nodeRules {
			var alone, together []string
			rec := func(into *[]string) port.Report {
				return func(pos token.Pos, format string, args ...any) {
					*into = append(*into, fmt.Sprintf("%d %s", pos, fmt.Sprintf(format, args...)))
				}
			}
			nr.CheckStore(tree, rec(&alone))
			v := nr.Visitor()
			visit, ok := v.Plan(tree, rec(&together))
			if !ok {
				t.Fatalf("%s: %s needs bodies of a full tree", name, nr.Name())
			}
			if visit {
				d.Add(nr.Kinds(), v.Visit)
			}
			d.Run(tree.Store)
			slices.Sort(alone)
			slices.Sort(together)
			if !slices.Equal(alone, together) {
				t.Errorf("%s: %s alone %q, dispatched %q", name, nr.Name(), alone, together)
			}
			total += len(alone)
		}
	}
	if total == 0 {
		t.Fatal("no finding to compare")
	}
}

func TestSeenKindsCoverTheKindsOfTheNodes(t *testing.T) {
	for name, src := range sources(t) {
		ast, err := parser.ParseFile(token.NewFileSet(), name, src, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			continue
		}
		s := shallow.FromAST(port.File{AST: ast, Src: []byte(src), Path: name}).Store
		for _, k := range s.Kind[1:] {
			if k != vx.KindNone && !shallow.Kinds(k).Intersects(s.Seen) {
				t.Fatalf("%s: kind %d is not in Seen", name, k)
			}
		}
	}
}

func TestNodeRulesReportOnlyOnTheKindsTheyDeclare(t *testing.T) {
	total := 0
	for name, src := range sources(t) {
		fset := token.NewFileSet()
		ast, err := parser.ParseFile(fset, name, src, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			continue
		}
		tree := shallow.FromAST(port.File{AST: ast, Src: []byte(src), Path: name, PkgPath: "m/pkg", Rel: "pkg", Module: "m"})
		for _, r := range rules.Default() {
			nr, ok := r.(shallow.NodeRule)
			if !ok {
				continue
			}
			var at vx.Kind
			v := nr.Visitor()
			visit, _ := v.Plan(tree, func(token.Pos, string, ...any) {
				total++
				if !nr.Kinds().Has(at) {
					t.Errorf("%s: %s reports on kind %d, outside its Kinds", name, nr.Name(), at)
				}
			})
			if !visit {
				continue
			}
			for id, k := range tree.Store.Kind[1:] {
				at = k
				v.Visit(vx.NodeID(id + 1))
			}
		}
	}
	if total == 0 {
		t.Fatal("no finding to check")
	}
}

func TestEachRuleRunsOncePerFileOrByNodeKind(t *testing.T) {
	byKind := map[string]bool{clockseam.Name: true, envroot.Name: true, forbidcall.Name: true, sliceremove.Name: true, hotregexp.Name: true, hotfmt.Name: true, silentskip.Name: true}
	for _, r := range rules.Default() {
		if _, ok := r.(shallow.Rule); !ok {
			t.Errorf("%s does not read the node store", r.Name())
		}
		if _, node := r.(shallow.NodeRule); node != byKind[r.Name()] {
			t.Errorf("%s: by node kind %v, want %v; a rule that walks the nodes is a NodeRule, any other runs once per file", r.Name(), node, byKind[r.Name()])
		}
	}
}

const overrideConfig = `overrides:
  - files: ['**']
    options:
      forbid-call: {exclude-dirs: [other]}
      clock-seam: {allow-dirs: [other]}
      env-root: {allow-dirs: [other]}
      layout: {forbidden-folders: [other]}
      deny-import: {lists: [{name: n, files: sources, deny: [{pkg: os, message: m}]}]}
      regexp-on-hot-path: {hot: [m/pkg]}
      fmt-on-hot-path: {hot: [m/pkg]}
`

func TestScopedRulesReadTheNodeStoreAndFindWhatCheckFinds(t *testing.T) {
	cfg, err := rules.Parse(".vxlint.yml", []byte(overrideConfig))
	if err != nil {
		t.Fatal(err)
	}
	built, err := rules.BuildFor(cfg)
	if err != nil {
		t.Fatal(err)
	}
	total := 0
	for _, r := range built {
		sr, ok := r.(shallow.Rule)
		if !ok {
			t.Errorf("%s: a scoped rule does not read the node store", r.Name())
			continue
		}
		_, pkg := r.(port.PackageRule)
		_, storePkg := r.(shallow.PackageRule)
		if pkg != storePkg {
			t.Errorf("%s: package rule %v, store package rule %v", r.Name(), pkg, storePkg)
		}
		for name, src := range sources(t) {
			fset := token.NewFileSet()
			ast, err := parser.ParseFile(fset, name, src, parser.ParseComments|parser.SkipObjectResolution)
			if err != nil {
				continue
			}
			f := port.File{AST: ast, Src: []byte(src), Path: name, PkgPath: "m/pkg", Rel: "pkg", Module: "m"}
			var viaCheck, viaStore []string
			rec := func(into *[]string) port.Report {
				return func(pos token.Pos, format string, args ...any) {
					*into = append(*into, fmt.Sprintf("%d %s", pos, fmt.Sprintf(format, args...)))
				}
			}
			r.Check(f, rec(&viaCheck))
			tree := shallow.FromAST(f)
			sr.CheckStore(tree, rec(&viaStore))
			if pr, ok := r.(port.PackageRule); ok {
				pr.CheckPackage(f, rec(&viaCheck))
				r.(shallow.PackageRule).CheckPackageStore(tree, rec(&viaStore))
			}
			slices.Sort(viaCheck)
			slices.Sort(viaStore)
			if !slices.Equal(viaCheck, viaStore) {
				t.Errorf("%s: %s Check %q, store %q", name, r.Name(), viaCheck, viaStore)
			}
			total += len(viaCheck)
		}
	}
	if total == 0 {
		t.Fatal("no finding to compare")
	}
}
