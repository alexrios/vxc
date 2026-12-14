package typed_test

import (
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/versatile-sh/vxc/lint/typed"
	"github.com/versatile-sh/vxc/lint/typed/internal/oracletest"
)

const runNamesSrc = "package n\n\nvar userId int\n\nvar userZqk int\n\nfunc Use() int { return userId + userZqk }\n"

func staticcheckRun(t *testing.T, dir string, settings map[string]map[string]any, hosted bool) []string {
	t.Helper()
	as, err := typed.Select([]string{"ST1003"})
	if err != nil {
		t.Fatal(err)
	}
	if settings != nil {
		as, err = typed.Configure(as, settings)
		if err != nil {
			t.Fatal(err)
		}
	}
	sc, err := typed.StaticcheckFor(settings)
	if err != nil {
		t.Fatal(err)
	}
	if hosted {
		as = oracletest.Hosted(as)
	}
	res, err := typed.Run(t.Context(), typed.Options{Dir: dir, Patterns: []string{"./..."}, Analyzers: as, Loader: typed.GoList{}, Workers: 2, Version: "v1", Levers: typed.AllLevers(), Staticcheck: sc})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Errors) > 0 {
		t.Fatalf("errors: %v", res.Errors)
	}
	var out []string
	for _, f := range res.Findings {
		if f.Rule == "ST1003" {
			out = append(out, f.Message)
		}
	}
	return out
}

func hasName(findings []string, name string) bool {
	for _, f := range findings {
		if strings.Contains(f, name) {
			return true
		}
	}
	return false
}

func TestConcurrentRunsKeepTheirOwnStaticcheckSettings(t *testing.T) {
	dir := fixture(t)
	writeFile(t, filepath.Join(dir, "n/n.go"), runNamesSrc)
	lax := map[string]map[string]any{"staticcheck": {"initialisms": []any{"ZQK"}}}
	strict := map[string]map[string]any{"staticcheck": {}}
	var wg sync.WaitGroup
	errs := make(chan string, 16)
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			settings, wantID, wantZqk := strict, true, false
			if i%2 == 1 {
				settings, wantID, wantZqk = lax, false, true
			}
			got := staticcheckRun(t, dir, settings, i%4 >= 2)
			if hasName(got, "userId") != wantID || hasName(got, "userZqk") != wantZqk {
				errs <- strings.Join(got, " | ")
			}
		}()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Errorf("a run read another run's staticcheck settings: %s", e)
	}
}

func TestGolangciStaticcheckRunIgnoresConfFileButNativeRunReadsIt(t *testing.T) {
	dir := fixture(t)
	writeFile(t, filepath.Join(dir, "n/n.go"), runNamesSrc)
	writeFile(t, filepath.Join(dir, "staticcheck.conf"), "initialisms = [\"ZQK\"]\n")
	for _, hosted := range []bool{false, true} {
		native := staticcheckRun(t, dir, nil, hosted)
		if hasName(native, "userId") || !hasName(native, "userZqk") {
			t.Fatalf("hosted=%v: native run did not read staticcheck.conf: %v", hosted, native)
		}
		golangci := staticcheckRun(t, dir, map[string]map[string]any{"staticcheck": {}}, hosted)
		if !hasName(golangci, "userId") || hasName(golangci, "userZqk") {
			t.Fatalf("hosted=%v: golangci run read staticcheck.conf: %v", hosted, golangci)
		}
	}
}
