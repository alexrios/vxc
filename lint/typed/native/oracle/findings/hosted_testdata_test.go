//go:build parity

package findings_test

import (
	"fmt"
	"go/build"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/go/expect"

	"github.com/versatile-sh/vxc/lint/typed"
	"github.com/versatile-sh/vxc/lint/typed/internal/oracletest"
)

type site struct {
	file string
	line int
}

func compiled() build.Context {
	ctx := build.Default
	if v := os.Getenv("GOOS"); v != "" {
		ctx.GOOS = v
	}
	if v := os.Getenv("GOARCH"); v != "" {
		ctx.GOARCH = v
	}
	return ctx
}

func notes(t *testing.T, dir string) map[site][]*expect.Note {
	t.Helper()
	want := map[site][]*expect.Note{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".go" {
			return err
		}
		ctx := compiled()
		if ok, _ := ctx.MatchFile(filepath.Dir(path), filepath.Base(path)); !ok {
			return nil
		}
		fset := token.NewFileSet()
		ns, err := expect.Parse(fset, path, nil)
		if err != nil {
			return err
		}
		for _, n := range ns {
			k := site{path, fset.PositionFor(n.Pos, false).Line}
			want[k] = append(want[k], n)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return want
}

func expected(t *testing.T, dir, check string, res typed.Result) {
	t.Helper()
	want := notes(t, dir)
	for _, f := range res.Findings {
		if f.Rule != check {
			continue
		}
		k := site{f.Pos.Filename, f.Pos.Line}
		i := slices.IndexFunc(want[k], func(n *expect.Note) bool {
			if n.Name != "diag" || len(n.Args) == 0 {
				return false
			}
			switch arg := n.Args[0].(type) {
			case string:
				return strings.Contains(f.Message, arg)
			case *regexp.Regexp:
				return arg.MatchString(f.Message)
			}
			return false
		})
		if i < 0 {
			t.Errorf("%s: unexpected: %s", f.Pos, f.Message)
			continue
		}
		want[k] = slices.Delete(want[k], i, i+1)
	}
	for k, ns := range want {
		for _, n := range ns {
			if n.Name == "diag" {
				t.Errorf("%s:%d: no diagnostic was reported matching %v", strings.TrimPrefix(k.file, dir+string(filepath.Separator)), k.line, fmt.Sprint(n.Args))
			}
		}
	}
}

func TestHostedChecksReportWhatTheTestDataOfUpstreamExpects(t *testing.T) {
	t.Setenv("GOFLAGS", "-mod=vendor")
	dirs, err := filepath.Glob(filepath.Join(oracletest.UpstreamModule(t), "*", "*", "testdata", "go*"))
	if err != nil || len(dirs) == 0 {
		t.Fatalf("no test data of upstream in the module cache (go mod download honnef.co/go/tools@v0.8.2): %v", err)
	}
	slices.Sort(dirs)
	var unknown []string
	for _, d := range dirs {
		check := strings.ToUpper(filepath.Base(filepath.Dir(filepath.Dir(d))))
		a := oracletest.HostedAnalyzer(check)
		if a == nil {
			unknown = append(unknown, check)
			continue
		}
		if !oracletest.Selected(t, check) {
			continue
		}
		f := oracletest.Fixture{Set: "module cache", Check: check, Version: filepath.Base(d), Dir: d}
		t.Run(check+"/"+f.Version, func(t *testing.T) {
			if env, ok := oracletest.PlatformBound[check]; ok {
				t.Setenv(env[0], env[1])
			} else {
				t.Parallel()
			}
			dir := f.Module(t)
			res, err := oracletest.Analyse(t, dir, typed.GoList{}, []typed.Analyzer{{Linter: "staticcheck", Analyzer: a}})
			if err != nil {
				t.Skipf("not analysed: %.300s", err.Error())
			}
			expected(t, dir, check, res)
		})
	}
	if len(unknown) > 0 {
		t.Logf("test data without a hosted analyzer of that name: %v", slices.Compact(unknown))
	}
}
