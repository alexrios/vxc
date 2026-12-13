package debug

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const (
	catalogFile    = "catalog.json"
	catalogSchema  = "vxc.debug.catalog/1"
	catalogWriteEv = "VXC_DEBUG_CATALOG"
)

type catalogName struct {
	Name string `json:"name"`
	Site string `json:"site"`
}

type catalogDynamic struct {
	Kind    string `json:"kind"`
	Site    string `json:"site"`
	Func    string `json:"func"`
	Pattern string `json:"pattern"`
}

type catalogDoc struct {
	Schema   string           `json:"schema"`
	Spans    []catalogName    `json:"spans"`
	Counters []catalogName    `json:"counters"`
	Events   []catalogName    `json:"events"`
	Dynamic  []catalogDynamic `json:"dynamic"`
}

func scanCatalog(t *testing.T, root string) catalogDoc {
	t.Helper()
	doc := catalogDoc{Schema: catalogSchema}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != root && (strings.HasPrefix(d.Name(), ".") || d.Name() == "testdata" || d.Name() == "vendor" || d.Name() == "node_modules" || d.Name() == "upstream") {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(p, ".go") && !strings.HasSuffix(p, "_test.go") {
			rel, _ := filepath.Rel(root, p)
			scanFile(t, p, filepath.ToSlash(rel), &doc)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range [][]catalogName{doc.Spans, doc.Counters, doc.Events} {
		slices.SortFunc(s, func(a, b catalogName) int { return strings.Compare(a.Name+a.Site, b.Name+b.Site) })
	}
	slices.SortFunc(doc.Dynamic, func(a, b catalogDynamic) int { return strings.Compare(a.Kind+a.Site+a.Func, b.Kind+b.Site+b.Func) })
	return doc
}

func scanFile(t *testing.T, path, rel string, doc *catalogDoc) {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	inside := rel == "kit/debug/registry.go" || strings.HasPrefix(rel, "kit/debug/") && f.Name.Name == "debug"
	alias := ""
	for _, im := range f.Imports {
		if v, _ := strconv.Unquote(im.Path.Value); v == debugImport {
			alias = "debug"
			if im.Name != nil {
				alias = im.Name.Name
			}
		}
	}
	if alias == "" && !inside {
		return
	}
	for _, decl := range f.Decls {
		fn, _ := decl.(*ast.FuncDecl)
		owner := ""
		if fn != nil {
			owner = fn.Name.Name
		}
		ast.Inspect(decl, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			fun := ""
			switch x := call.Fun.(type) {
			case *ast.SelectorExpr:
				if id, ok := x.X.(*ast.Ident); ok && id.Name == alias && alias != "" {
					fun = x.Sel.Name
				}
			case *ast.Ident:
				if inside && (x.Name == "NewSpan" || x.Name == "NewCounter" || x.Name == "Event") && rel != "kit/debug/registry.go" && rel != "kit/debug/events.go" {
					fun = x.Name
				}
			}
			if (fun != "NewSpan" && fun != "NewCounter" && fun != "Event") || len(call.Args) == 0 {
				return true
			}
			kind := map[string]string{"NewSpan": "span", "NewCounter": "counter", "Event": "event"}[fun]
			if lit, ok := call.Args[0].(*ast.BasicLit); ok && lit.Kind == token.STRING {
				name, _ := strconv.Unquote(lit.Value)
				row := catalogName{Name: name, Site: rel}
				switch kind {
				case "span":
					doc.Spans = append(doc.Spans, row)
				case "counter":
					doc.Counters = append(doc.Counters, row)
				default:
					doc.Events = append(doc.Events, row)
				}
				return true
			}
			doc.Dynamic = append(doc.Dynamic, catalogDynamic{Kind: kind, Site: rel, Func: owner})
			return true
		})
	}
}

func dedupe(rows []catalogName) []catalogName {
	return slices.CompactFunc(rows, func(a, b catalogName) bool { return a == b })
}

func dedupeDynamic(rows []catalogDynamic) []catalogDynamic {
	return slices.CompactFunc(rows, func(a, b catalogDynamic) bool { return a.Kind == b.Kind && a.Site == b.Site && a.Func == b.Func })
}

func loadCatalog(t *testing.T) catalogDoc {
	t.Helper()
	raw, err := os.ReadFile(catalogFile)
	if err != nil {
		t.Fatal(err)
	}
	var d catalogDoc
	if err := json.Unmarshal(raw, &d); err != nil {
		t.Fatalf("%s: %v", catalogFile, err)
	}
	return d
}

func namesOf(rows []catalogName) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.Name + " (" + r.Site + ")"
	}
	return out
}

func diffNames(what string, got, want []catalogName) []string {
	var out []string
	g, w := namesOf(dedupe(got)), namesOf(dedupe(want))
	for _, n := range g {
		if !slices.Contains(w, n) {
			out = append(out, fmt.Sprintf("%s %s is in the code and not in %s: run VXC_DEBUG_CATALOG=write go test -run TestCatalog ./debug/", what, n, catalogFile))
		}
	}
	for _, n := range w {
		if !slices.Contains(g, n) {
			out = append(out, fmt.Sprintf("%s %s is in %s and no longer in the code: run VXC_DEBUG_CATALOG=write go test -run TestCatalog ./debug/", what, n, catalogFile))
		}
	}
	return out
}

func catalogProblems(code, have catalogDoc) []string {
	out := diffNames("span", code.Spans, have.Spans)
	out = append(out, diffNames("counter", code.Counters, have.Counters)...)
	out = append(out, diffNames("event kind", code.Events, have.Events)...)
	for _, c := range dedupeDynamic(code.Dynamic) {
		i := slices.IndexFunc(have.Dynamic, func(d catalogDynamic) bool { return d.Kind == c.Kind && d.Site == c.Site && d.Func == c.Func })
		switch {
		case i < 0:
			out = append(out, fmt.Sprintf("%s name built at run time in %s %s is not in %s: add it with its pattern", c.Kind, c.Site, c.Func, catalogFile))
		case have.Dynamic[i].Pattern == "":
			out = append(out, fmt.Sprintf("%s name built at run time in %s %s has no pattern in %s", c.Kind, c.Site, c.Func, catalogFile))
		}
	}
	for _, d := range have.Dynamic {
		if !slices.ContainsFunc(code.Dynamic, func(c catalogDynamic) bool { return d.Kind == c.Kind && d.Site == c.Site && d.Func == c.Func }) {
			out = append(out, fmt.Sprintf("%s pattern of %s %s is in %s and no longer in the code", d.Kind, d.Site, d.Func, catalogFile))
		}
	}
	if have.Schema != catalogSchema {
		out = append(out, fmt.Sprintf("%s schema is %q, want %q", catalogFile, have.Schema, catalogSchema))
	}
	return out
}

func TestCatalogNamesEverySpanCounterAndEventOfTheCode(t *testing.T) {
	code := scanCatalog(t, filepath.Join("..", ".."))
	code.Spans, code.Counters, code.Events = dedupe(code.Spans), dedupe(code.Counters), dedupe(code.Events)
	code.Dynamic = dedupeDynamic(code.Dynamic)
	if os.Getenv(catalogWriteEv) == "write" {
		for i := range code.Dynamic {
			if old := loadCatalogIfAny(); old != nil {
				for _, d := range old.Dynamic {
					if d.Kind == code.Dynamic[i].Kind && d.Site == code.Dynamic[i].Site && d.Func == code.Dynamic[i].Func {
						code.Dynamic[i].Pattern = d.Pattern
					}
				}
			}
		}
		raw, err := json.MarshalIndent(code, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(catalogFile, append(raw, '\n'), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range catalogProblems(code, loadCatalog(t)) {
		t.Error(p)
	}
}

func loadCatalogIfAny() *catalogDoc {
	raw, err := os.ReadFile(catalogFile)
	if err != nil {
		return nil
	}
	var d catalogDoc
	if json.Unmarshal(raw, &d) != nil {
		return nil
	}
	return &d
}

func TestCatalogCheckFailsOnAnUncataloguedNameAndAnEmptyPattern(t *testing.T) {
	have := catalogDoc{Schema: catalogSchema, Spans: []catalogName{{"a.b", "x.go"}}, Dynamic: []catalogDynamic{{Kind: "span", Site: "y.go", Func: "f"}}}
	code := catalogDoc{Spans: []catalogName{{"a.b", "x.go"}, {"a.c", "x.go"}}, Counters: []catalogName{{"n", "x.go"}}, Dynamic: []catalogDynamic{{Kind: "span", Site: "y.go", Func: "f"}}}
	got := strings.Join(catalogProblems(code, have), "\n")
	for _, want := range []string{"span a.c (x.go) is in the code", "counter n (x.go) is in the code", "has no pattern"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if clean := catalogProblems(catalogDoc{Spans: have.Spans}, catalogDoc{Schema: catalogSchema, Spans: have.Spans}); len(clean) != 0 {
		t.Errorf("clean catalog: %v", clean)
	}
}
