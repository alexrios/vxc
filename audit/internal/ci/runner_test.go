package ci

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const fakeEvents = `{"Action":"run","Package":"example.com/fx/a","Test":"TestAdd"}
{"Action":"pass","Package":"example.com/fx/a","Test":"TestAdd","Elapsed":0.01}
{"Action":"pass","Package":"example.com/fx/a","Elapsed":0.02}
`

func fakeVxtest(t *testing.T, code int, events string) string {
	t.Helper()
	dir := t.TempDir()
	body := "#!/bin/sh\necho \"$@\" > " + filepath.Join(dir, "args") + "\ncat <<'EOF'\n" + events + "EOF\nexit " + itoa(code) + "\n"
	bin := filepath.Join(dir, "vxtest")
	if err := os.WriteFile(bin, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin
}

func itoa(n int) string { return sprintf("%d", n) }

func warmCache(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "entry"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestChooseRunner(t *testing.T) {
	bin := fakeVxtest(t, 0, fakeEvents)
	cases := []struct {
		name string
		opts Options
		path string
		env  string
		want string
	}{
		{"no cache configured", Options{VxtestBin: bin}, "", "", runnerGoTest},
		{"cache absent", Options{VxtestCache: filepath.Join(t.TempDir(), "none"), VxtestBin: bin}, "", "", runnerVxtest},
		{"cache empty", Options{VxtestCache: t.TempDir(), VxtestBin: bin}, "", "", runnerVxtest},
		{"default cache under the state dir", Options{CacheDir: t.TempDir(), VxtestBin: bin}, "", "", runnerVxtest},
		{"default cache, binary on PATH", Options{CacheDir: t.TempDir()}, filepath.Dir(bin), "", runnerVxtest},
		{"default cache, no binary", Options{CacheDir: t.TempDir()}, t.TempDir(), "", runnerGoTest},
		{"explicitly off", Options{CacheDir: t.TempDir(), VxtestBin: "off"}, filepath.Dir(bin), "", runnerGoTest},
		{"warm cache, explicit binary", Options{VxtestCache: warmCache(t), VxtestBin: bin}, "", "", runnerVxtest},
		{"warm cache, binary missing", Options{VxtestCache: warmCache(t), VxtestBin: filepath.Join(t.TempDir(), "nope")}, "", "", runnerGoTest},
		{"warm cache, binary on PATH", Options{VxtestCache: warmCache(t)}, filepath.Dir(bin), "", runnerVxtest},
		{"warm cache, no binary anywhere", Options{VxtestCache: warmCache(t)}, t.TempDir(), "", runnerGoTest},
		{"cache from the environment", Options{}, filepath.Dir(bin), warmCache(t), runnerVxtest},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("PATH", c.path)
			t.Setenv("VXTEST_CACHE", c.env)
			got := chooseRunner(c.opts)
			if got.name != c.want || got.reason == "" {
				t.Fatalf("runner = %q (%s), want %q", got.name, got.reason, c.want)
			}
		})
	}
}

func TestWholeTestUsesVxtestOnWarmCache(t *testing.T) {
	bin := fakeVxtest(t, 0, fakeEvents)
	cache := warmCache(t)
	opts := Options{Dir: t.TempDir(), VxtestCache: cache, VxtestBin: bin, NoVet: true}
	out, name, reason := wholeTest(t.Context(), opts, []string{"./..."})
	if name != runnerVxtest || !strings.Contains(reason, cache) {
		t.Fatalf("runner %q (%s), want vxtest", name, reason)
	}
	if p := out.pkgs["example.com/fx/a"]; p == nil || p.Failed || len(p.Tests) != 1 {
		t.Fatalf("events not parsed: %+v", out.pkgs)
	}
	args, _ := os.ReadFile(filepath.Join(filepath.Dir(bin), "args"))
	want := "-cache " + cache + " -all ./... -- -json -timeout=10m -vet=off"
	if strings.TrimSpace(string(args)) != want {
		t.Fatalf("args %q, want %q", args, want)
	}
}

func TestWholeTestFallsBackOnExit2(t *testing.T) {
	bin := fakeVxtest(t, 2, "")
	dir := fixture(t, base)
	opts := Options{Dir: dir, VxtestCache: warmCache(t), VxtestBin: bin}
	out, name, reason := wholeTest(t.Context(), opts, []string{"./..."})
	if name != runnerGoTest || !strings.Contains(reason, "fell back") {
		t.Fatalf("runner %q (%s), want the go test fallback", name, reason)
	}
	if out.pkgs["example.com/fx/a"] == nil {
		t.Fatalf("go test did not run after the fallback: %+v", out.pkgs)
	}
}

func TestWholeTestKeepsGoTestFailureCode(t *testing.T) {
	failing := `{"Action":"fail","Package":"example.com/fx/a","Test":"TestAdd","Elapsed":0.01}
{"Action":"fail","Package":"example.com/fx/a","Elapsed":0.02}
`
	bin := fakeVxtest(t, 1, failing)
	opts := Options{Dir: t.TempDir(), VxtestCache: warmCache(t), VxtestBin: bin}
	out, name, _ := wholeTest(t.Context(), opts, []string{"./..."})
	if name != runnerVxtest || !out.pkgs["example.com/fx/a"].Failed {
		t.Fatalf("a failing vxtest run must be reported as is: %q %+v", name, out.pkgs)
	}
}

func TestVxtestRunnerReportMatchesGoTest(t *testing.T) {
	dir := fixture(t, base)
	goRes := runFull(t, dir, Options{})
	var events strings.Builder
	for _, p := range goRes.Run.Packages {
		for _, tc := range p.Tests {
			events.WriteString(sprintf("{\"Action\":\"%s\",\"Package\":\"%s\",\"Test\":\"%s\",\"Elapsed\":%v}\n", tc.Status, p.Package, tc.Name, tc.Seconds))
		}
		events.WriteString(sprintf("{\"Action\":\"pass\",\"Package\":\"%s\",\"Elapsed\":%v}\n", p.Package, float64(p.WallMS)/1000))
	}
	bin := fakeVxtest(t, 0, events.String())
	vxRes := runFull(t, dir, Options{VxtestCache: warmCache(t), VxtestBin: bin})
	if goRes.Run.Runner != runnerGoTest || vxRes.Run.Runner != runnerVxtest || vxRes.Run.RunnerReason == "" {
		t.Fatalf("runner not recorded: %q / %q (%q)", goRes.Run.Runner, vxRes.Run.Runner, vxRes.Run.RunnerReason)
	}
	if vxRes.Pass != goRes.Pass || vxRes.Run.Tests != goRes.Run.Tests || vxRes.Run.Failed != goRes.Run.Failed || vxRes.Run.Flaky != goRes.Run.Flaky {
		t.Fatalf("counts differ: go %+v vx %+v", goRes.Run, vxRes.Run)
	}
	if len(vxRes.Findings(nil)) != len(goRes.Findings(nil)) {
		t.Fatal("findings differ between the runners")
	}
	var sum strings.Builder
	vxRes.Summary(&sum)
	if !strings.Contains(sum.String(), "runner vxtest: warm vxtest cache") {
		t.Fatalf("summary lacks the runner line:\n%s", sum.String())
	}
	if tr := vxRes.TestRun(); tr.Runner != runnerVxtest {
		t.Fatalf("report runner %q", tr.Runner)
	}
}

func runFull(t *testing.T, dir string, extra Options) *Result {
	t.Helper()
	opts := options(t, dir)
	opts.Full = true
	opts.NoFast = false
	opts.VxtestCache, opts.VxtestBin = extra.VxtestCache, extra.VxtestBin
	res, err := Execute(t.Context(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Plan.Fast {
		t.Fatal("expected the fast path")
	}
	return res
}

func TestWarmVxtestCacheTakesTheFastPath(t *testing.T) {
	bin := fakeVxtest(t, 0, fakeEvents)
	opts := Options{Base: "HEAD", CacheDir: t.TempDir(), VxtestCache: warmCache(t), VxtestBin: bin}
	storeFast(opts.CacheDir, fastState{FullMS: 10000, PlanMS: 1, OverheadMS: 1, Skipped: 0.9})
	if _, fast := fastReason(opts); !fast {
		t.Fatal("a warm vxtest cache must take the fast path")
	}
	opts.VxtestCache, opts.VxtestBin = "", "off"
	t.Setenv("VXTEST_CACHE", "")
	if _, fast := fastReason(opts); fast {
		t.Fatal("with vxtest off the learned decision stands")
	}
	opts.VxtestCache, opts.VxtestBin, opts.NoFast = warmCache(t), bin, true
	if _, fast := fastReason(opts); fast {
		t.Fatal("-fast=false must win over vxtest")
	}
}

func TestWholeTestFallsBackWhenVxtestCrashesWithoutReport(t *testing.T) {
	bin := fakeVxtest(t, 1, "")
	dir := fixture(t, base)
	opts := Options{Dir: dir, CacheDir: t.TempDir(), VxtestBin: bin}
	out, name, reason := wholeTest(t.Context(), opts, []string{"./..."})
	if name != runnerGoTest || !strings.Contains(reason, "fell back") || out.pkgs["example.com/fx/a"] == nil {
		t.Fatalf("runner %q (%s) %+v, want the go test fallback", name, reason, out.pkgs)
	}
}

func TestVxtestKeepsSetupFailureOfPackagesWithoutTests(t *testing.T) {
	files := map[string]string{
		"go.mod":      "module example.com/fx\n\ngo 1.22\n",
		"a/a.go":      "package a\n\nfunc Add(x, y int) int { return x + y }\n",
		"a/a_test.go": "package a\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) {}\n",
		"web/web.go":  "package web\n\nimport \"embed\"\n\n//go:embed dist\nvar Assets embed.FS\n",
	}
	dir := fixture(t, files)
	events := fakeEvents + `{"Action":"output","Package":"example.com/fx/web","Output":"?   \texample.com/fx/web\t[no test files]\n"}
{"Action":"skip","Package":"example.com/fx/web","Elapsed":0}
`
	bin := fakeVxtest(t, 0, events)
	opts := Options{Dir: dir, CacheDir: t.TempDir(), VxtestBin: bin, NoVet: true}
	out, name, _ := wholeTest(t.Context(), opts, []string{"./..."})
	if name != runnerVxtest {
		t.Fatalf("runner %q, want vxtest", name)
	}
	if p := out.pkgs["example.com/fx/web"]; p == nil || !p.Failed {
		t.Fatalf("a setup failure must not hide behind no test files: %+v", out.pkgs["example.com/fx/web"])
	}
	if p := out.pkgs["example.com/fx/a"]; p == nil || p.Failed {
		t.Fatalf("a tested package must keep the vxtest verdict: %+v", p)
	}
}

func TestSetupFailuresMatchGoTestSetupFailure(t *testing.T) {
	files := map[string]string{
		"go.mod":     "module example.com/fx\n\ngo 1.22\n",
		"ok/ok.go":   "package ok\n",
		"emb/emb.go": "package emb\n\nimport \"embed\"\n\n//go:embed dist\nvar Assets embed.FS\n",
		"dep/dep.go": "package dep\n\nimport _ \"example.com/fx/emb\"\n",
		"imp/imp.go": "package imp\n\nimport _ \"example.com/fx/missing\"\n",
		"typ/typ.go": "package typ\n\nvar X int = \"s\"\n",
		"use/use.go": "package use\n\nimport _ \"example.com/fx/typ\"\n",
		"ok2/ok2.go": "package ok2\n\nimport _ \"example.com/fx/ok\"\n",
	}
	dir := fixture(t, files)
	opts := Options{Dir: dir}
	paths := []string{"example.com/fx/ok", "example.com/fx/emb", "example.com/fx/dep", "example.com/fx/imp", "example.com/fx/typ", "example.com/fx/use", "example.com/fx/ok2"}
	got := setupFailures(t.Context(), opts, paths)
	want := goTestJSON(t.Context(), opts, paths, nil)
	for _, path := range paths {
		_, listed := got[path]
		p := want.pkgs[path]
		failed := p != nil && p.Failed
		if listed != failed {
			t.Errorf("%s: setupFailures flags %v, go test setup failure %v (%+v)", path, listed, failed, p)
		}
	}
	if len(got) < 5 {
		t.Fatalf("fixture must hold at least the embed, dependent and import failures, got %v", got)
	}
}
