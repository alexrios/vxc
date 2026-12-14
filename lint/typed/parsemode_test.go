package typed

import (
	"go/parser"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/host"
)

var objectRead = regexp.MustCompile(`\.Obj\b([^(]|$)|\.Unresolved\b|\bast\.Scope\b|astutil\.(UsesImport|DeleteImport|DeleteNamedImport)\b`)

var objectReadAllowed = map[string]string{
	"github.com/versatile-sh/vxc/lint/typed/native/sa1019/stdlib.go":                                    "API names in a table",
	"golang.org/x/tools/go/ast/astutil/imports.go":                                                      "UsesImport and DeleteNamedImport, flagged at their callers",
	"golang.org/x/tools/internal/stdlib/manifest.go":                                                    "API names in a table",
	"golang.org/x/tools/internal/astutil/clone.go":                                                      "skips the object fields",
	"golang.org/x/tools/internal/astutil/equal.go":                                                      "skips the object fields",
	"golang.org/x/tools/internal/astutil/free/free.go":                                                  "a doc comment",
	"golang.org/x/tools/internal/refactor/inline/inline.go":                                             "skips the object fields when cloning",
	"golang.org/x/tools/internal/typeparams/copytermlist.go":                                            "copies the field in a code generator",
	"github.com/versatile-sh/vxc/tools/staticcheck/internal/xtools-internal/astutil/clone.go":           "skips the object fields",
	"github.com/versatile-sh/vxc/tools/staticcheck/internal/xtools-internal/astutil/equal.go":           "skips the object fields",
	"github.com/versatile-sh/vxc/tools/staticcheck/internal/xtools-internal/typeparams/copytermlist.go": "copies the field in a code generator",
	"github.com/versatile-sh/vxc/tools/staticcheck/knowledge/deprecated.go":                             "API names in a table",
}

var wrappedRunOwner = map[string]string{
	"inline":   "golang.org/x/tools/go/analysis/passes/inline",
	"nlreturn": "github.com/ssgreg/nlreturn/v2/pkg/nlreturn",
}

func TestObjectReadersMatchTheAnalyzerSources(t *testing.T) {
	var all []*analysis.Analyzer
	for _, n := range Names() {
		all = append(all, Registry[n].Analyzer)
	}
	for _, l := range host.Linters {
		all = append(all, l.Analyzer)
	}
	run := closure(append(all, host.GovetPasses...))
	pkgOf := map[*analysis.Analyzer]string{}
	args := []string{"list", "-deps", "-f", "{{if not .Standard}}{{.ImportPath}}|{{.Dir}}|{{join .GoFiles \",\"}}|{{join .Imports \",\"}}{{end}}"}
	for _, a := range run {
		name := runtime.FuncForPC(reflect.ValueOf(a.Run).Pointer()).Name()
		slash := strings.LastIndex(name, "/")
		pkgOf[a] = name[:slash+strings.Index(name[slash:], ".")]
		if owner, ok := wrappedRunOwner[a.Name]; ok && strings.HasSuffix(pkgOf[a], "/lint/host") {
			pkgOf[a] = owner
		} else if a == Registry["inline"].Analyzer && strings.HasSuffix(pkgOf[a], "/lint/typed/native") {
			pkgOf[a] += "/inline"
		}
		args = append(args, pkgOf[a])
	}
	out, err := exec.Command("go", args...).Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	reads := map[string]bool{}
	imports := map[string][]string{}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if line == "" {
			continue
		}
		f := strings.Split(line, "|")
		imports[f[0]] = strings.Split(f[3], ",")
		path := strings.Replace(f[0], "github.com/versatile-sh/vxc/lint/typed/native/internal/xtools/", "golang.org/x/tools/internal/", 1)
		for _, name := range strings.Split(f[2], ",") {
			if name == "" {
				continue
			}
			b, err := os.ReadFile(filepath.Join(f[1], name))
			if err != nil {
				t.Fatal(err)
			}
			if objectRead.Match(b) && objectReadAllowed[path+"/"+name] == "" {
				reads[f[0]] = true
			}
		}
	}
	own := map[string]bool{}
	for _, p := range pkgOf {
		own[p] = true
	}
	var deep func(string, map[string]bool) bool
	deep = func(p string, seen map[string]bool) bool {
		if seen[p] {
			return false
		}
		seen[p] = true
		if reads[p] {
			return true
		}
		for _, q := range imports[p] {
			if !own[q] && deep(q, seen) {
				return true
			}
		}
		return false
	}
	byName := map[string]bool{}
	for _, a := range run {
		if _, ok := imports[pkgOf[a]]; !ok {
			t.Fatalf("%s: go list did not list %s", a.Name, pkgOf[a])
		}
		if deep(pkgOf[a], map[string]bool{}) {
			byName[a.Name] = true
		}
	}
	for _, a := range run {
		if r := byName[a.Name]; r != readsObjects(a) {
			t.Errorf("%s (%s): reads go/ast objects = %v, objectReaders says %v", a.Name, pkgOf[a], r, readsObjects(a))
		}
	}
}

func TestParseModeResolvesObjectsOnlyForTheirReaders(t *testing.T) {
	plain := []*analysis.Analyzer{Registry["SA4006"].Analyzer}
	reader := append(plain, Registry["unreachable"].Analyzer)
	cases := []struct {
		m    mode
		run  []*analysis.Analyzer
		want parser.Mode
	}{
		{modeSig, reader, parser.SkipObjectResolution},
		{modeFacts, plain, parser.AllErrors | parser.ParseComments | parser.SkipObjectResolution},
		{modeFacts, factRun(t).run, parser.AllErrors | parser.ParseComments | parser.SkipObjectResolution},
		{modeFull, plain, parser.AllErrors | parser.ParseComments | parser.SkipObjectResolution},
		{modeFull, reader, parser.AllErrors | parser.ParseComments},
	}
	for _, c := range cases {
		if got := parseMode(c.m, c.run); got != c.want {
			t.Errorf("parseMode(%s, %d analyzers) = %v, want %v", c.m, len(c.run), got, c.want)
		}
	}
}
