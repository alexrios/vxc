package main

import (
	"bytes"
	"flag"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/engine"
	"github.com/versatile-sh/vxc/audit/internal/policy"
)

var notRunSettings = []string{
	"allow-partial", "baseline", "builder", "config", "cpuprofile", "detail", "deterministic", "each-build", "emit-mutants", "enumerate", "env",
	"fail-under", "format", "keep", "list-mutants", "matrix", "max-survived", "modules", "mutate", "o", "one-build", "oracle", "overlap-prep", "owners", "perf",
	"perf-prove", "pin-history", "policy", "print-config", "prune", "q", "recheck", "runs-per-month", "scale", "scale-list",
	"scale-only", "scale-seed", "scope", "select", "serial-builds", "setup", "shard", "tags", "test-memory-limit", "type-loader", "thorough",
	"trace-phases", "include-vendored", "progress", "unsafe-inplace", "update-baseline", "usd-per-minute", "verify-standalone",
}

func configDir(t *testing.T, files map[string]string) {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
	old := baseRef
	baseRef = func(string) string { return "origin/main" }
	t.Cleanup(func() { baseRef = old })
}

func sourceOf(o options, key string) string {
	for _, r := range o.effective.run {
		if r.key == key {
			return r.source
		}
	}
	return "missing"
}

func TestEveryRunKeyMapsToARealFlag(t *testing.T) {
	var o options
	fs := flag.NewFlagSet("x", flag.ContinueOnError)
	bindFlags(fs, &o)
	for _, r := range runKeys {
		if fs.Lookup(r.flag) == nil {
			t.Errorf("run key %q maps to the missing flag -%s", r.key, r.flag)
		}
	}
}

func TestEveryFlagIsARunKeyOrAConsciousExclusion(t *testing.T) {
	var o options
	fs := flag.NewFlagSet("x", flag.ContinueOnError)
	bindFlags(fs, &o)
	fs.VisitAll(func(f *flag.Flag) {
		isKey := slices.ContainsFunc(runKeys, func(r runKey) bool { return r.flag == f.Name })
		if !isKey && !slices.Contains(notRunSettings, f.Name) {
			t.Errorf("flag -%s is neither a run: key nor listed in notRunSettings: add it to runKeys, the README and the config example, or exclude it on purpose", f.Name)
		}
		if isKey && slices.Contains(notRunSettings, f.Name) {
			t.Errorf("flag -%s is both a run: key and an exclusion", f.Name)
		}
	})
}

func TestRunConfigReadsEveryKey(t *testing.T) {
	configDir(t, map[string]string{".vxaudit.yaml": `run:
  level: standard
  operators: cond,arith
  since: HEAD~3
  only:
    - a.go:1:2:cond
  exclude: [vendor/**, "**/*_gen.go"]
  arid: false
  budget: 90s
  jobs: 3
  timeout_factor: 4.5
  min_timeout: 250ms
  max_timeout: 1m
  verdict: votes
  confirm_survivors: false
  cache: ""
`})
	o, err := parseFlags([]string{"-mutate"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if o.operators != "cond,arith" || o.since != "HEAD~3" || !o.only["a.go:1:2:cond"] || o.arid || o.budget != 90*time.Second || o.jobs != 3 ||
		o.timeoutFactor != 4.5 || o.minTimeout != 250*time.Millisecond || o.maxTimeout != time.Minute || o.verdict != "votes" || o.confirmSurvivors || o.cacheDir != "" ||
		!slices.Equal(o.exclude, []string{"vendor/**", "**/*_gen.go"}) {
		t.Fatalf("options = %+v", o)
	}
	if got := sourceOf(o, "jobs"); got != ".vxaudit.yaml:10" {
		t.Fatalf("jobs source = %q", got)
	}
}

func TestRunConfigUnknownKeyNamesTheLine(t *testing.T) {
	configDir(t, map[string]string{".vxaudit.yaml": "run:\n  jobs: 2\n  turbo: true\n"})
	_, err := parseFlags(nil, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "line 3") || !strings.Contains(err.Error(), `"turbo"`) {
		t.Fatalf("err = %v", err)
	}
	configDir(t, map[string]string{".vxaudit.yaml": "min_score: 0.5\nmin_scor: 1\n"})
	if _, err = parseFlags(nil, io.Discard); err == nil || !strings.Contains(err.Error(), "line 2") {
		t.Fatalf("gate err = %v", err)
	}
}

func TestRunConfigBadValueNamesTheLine(t *testing.T) {
	configDir(t, map[string]string{".vxaudit.yaml": "run:\n  jobs: many\n"})
	if _, err := parseFlags(nil, io.Discard); err == nil || !strings.Contains(err.Error(), "line 2") || !strings.Contains(err.Error(), "run.jobs") {
		t.Fatalf("err = %v", err)
	}
	configDir(t, map[string]string{".vxaudit.yaml": "run:\n  level: reckless\n"})
	if _, err := parseFlags(nil, io.Discard); err == nil || !strings.Contains(err.Error(), "line 2") {
		t.Fatalf("level err = %v", err)
	}
}

func TestRunConfigPrecedenceFlagFileLevelDefault(t *testing.T) {
	configDir(t, map[string]string{".vxaudit.yaml": "run:\n  level: quick\n  jobs: 3\n  operators: cond\n"})
	o, err := parseFlags([]string{"-mutate", "-j", "5"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	checks := map[string]string{"jobs": "flag -j", "operators": ".vxaudit.yaml:4", "budget": "level quick", "arid": "level quick", "since": "level quick", "verdict": "default"}
	for key, want := range checks {
		if got := sourceOf(o, key); got != want {
			t.Errorf("%s source = %q, want %q", key, got, want)
		}
	}
	if o.jobs != 5 || o.operators != "cond" || o.budget != 2*time.Minute || o.since != "origin/main" || o.verdict != "exact" {
		t.Fatalf("options = %+v", o)
	}
}

func TestLevelPresets(t *testing.T) {
	configDir(t, nil)
	quick, err := parseFlags([]string{"-mutate", "-level", "quick"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if quick.operators != quickOperators || quick.budget != 2*time.Minute || !quick.arid || quick.since != "origin/main" {
		t.Fatalf("quick = %+v", quick)
	}
	baseRef = func(string) string { return "" }
	noBase, err := parseFlags([]string{"-mutate", "-level", "quick"}, io.Discard)
	if err != nil || noBase.since != "" {
		t.Fatalf("quick without a base ref: since %q, err %v", noBase.since, err)
	}
	std, err := parseFlags([]string{"-mutate", "-level", "standard"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	def, err := parseFlags([]string{"-mutate"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if std.operators != engine.DefaultOperators || std.budget != 0 || std.since != "" || std.confirmSurvivors != def.confirmSurvivors || std.jobs != def.jobs || std.arid != def.arid {
		t.Fatalf("standard differs from the defaults: %+v", std)
	}
	thorough, err := parseFlags([]string{"-mutate", "-level", "thorough", "-confirm-survivors=false"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if thorough.operators != engine.All || thorough.budget != 0 || thorough.confirmSurvivors {
		t.Fatalf("thorough = %+v", thorough)
	}
	thorough, err = parseFlags([]string{"-mutate", "-level", "thorough"}, io.Discard)
	if err != nil || !thorough.confirmSurvivors {
		t.Fatalf("thorough confirm = %+v %v", thorough.confirmSurvivors, err)
	}
}

func TestLevelWithoutMutateLeavesTheMutationKnobsAlone(t *testing.T) {
	configDir(t, map[string]string{".vxaudit.yaml": "run:\n  level: quick\n  budget: 5m\n"})
	o, err := parseFlags(nil, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if o.operators != engine.DefaultOperators || o.budget != 0 || !strings.Contains(sourceOf(o, "budget"), "needs -mutate") {
		t.Fatalf("options = %+v, budget source %q", o, sourceOf(o, "budget"))
	}
}

func TestThoroughFlagBeatsTheFileAndThePreset(t *testing.T) {
	configDir(t, map[string]string{".vxaudit.yaml": "run:\n  level: quick\n  operators: cond\n"})
	o, err := parseFlags([]string{"-thorough"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if o.operators != "all" || sourceOf(o, "operators") != "flag -thorough" {
		t.Fatalf("operators %q from %q", o.operators, sourceOf(o, "operators"))
	}
}

func TestTwoConfigFilesExitTwo(t *testing.T) {
	configDir(t, map[string]string{".vxaudit.yaml": "run:\n  jobs: 2\n", ".vxaudit.json": "{}"})
	var out, errOut bytes.Buffer
	if code := run([]string{"-q"}, &out, &errOut); code != 2 || !strings.Contains(errOut.String(), "both exist") {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
}

func TestJSONPolicyIsStillRead(t *testing.T) {
	configDir(t, map[string]string{".vxaudit.json": `{"min_score": 0.7}`})
	o, err := parseFlags(nil, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if len(o.effective.gate) != 1 || o.effective.gate[0].key != "min_score" || o.effective.gate[0].value != "0.7" {
		t.Fatalf("gate rows = %+v", o.effective.gate)
	}
}

func TestConfigSubcommandPrintsValuesWithSources(t *testing.T) {
	configDir(t, map[string]string{".vxaudit.yaml": "run:\n  jobs: 3\nmin_score: 0.8\nmax_survived: 9\n"})
	var out, errOut bytes.Buffer
	if code := run([]string{"config", "-mutate", "-max-survived", "2"}, &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	text := out.String()
	for _, want := range []string{"config file: .vxaudit.yaml", "jobs", ".vxaudit.yaml:2", "default", "min_score", "0.8", ".vxaudit.yaml:3", "max_survived", "flag -max-survived"} {
		if !strings.Contains(text, want) {
			t.Errorf("output lacks %q:\n%s", want, text)
		}
	}
}

func TestExplicitConfigFlagAndPolicyAliasAgree(t *testing.T) {
	configDir(t, map[string]string{"ci.yaml": "run:\n  jobs: 6\n"})
	for _, name := range []string{"-config", "-policy"} {
		o, err := parseFlags([]string{name, "ci.yaml"}, io.Discard)
		if err != nil || o.jobs != 6 {
			t.Fatalf("%s: jobs %d err %v", name, o.jobs, err)
		}
	}
}

func TestExcludeDropsFilesAndFindings(t *testing.T) {
	configDir(t, map[string]string{".vxaudit.yaml": "run:\n  exclude: [\"internal/gen/**\", \"*_gen.go\"]\n"})
	o, err := parseFlags(nil, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if !excluded(o.exclude, "internal/gen/x/a.go") || !excluded(o.exclude, "pkg/a_gen.go") || excluded(o.exclude, "pkg/a.go") {
		t.Fatalf("globs %v", o.exclude)
	}
}

func TestMigrateWritesYAMLByDefaultAndJSONOnRequest(t *testing.T) {
	repo := t.TempDir()
	if err := os.CopyFS(repo, os.DirFS(filepath.Join("..", "..", "internal", "migrate", "testdata", "gorgon"))); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if code := run([]string{"migrate", "-from", "gorgon", "-home", t.TempDir(), repo}, &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	p, err := policy.Load(filepath.Join(repo, ".vxaudit.yaml"))
	if err != nil || p.MinScore == nil || *p.MinScore != 0.8 {
		t.Fatalf("yaml policy = %+v, %v", p, err)
	}
	repo2 := t.TempDir()
	if err := os.CopyFS(repo2, os.DirFS(repo)); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(repo2, ".vxaudit.yaml")); err != nil {
		t.Fatal(err)
	}
	if code := run([]string{"migrate", "-from", "gorgon", "-o", "x.json", "-home", t.TempDir(), repo2}, &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	data, err := os.ReadFile(filepath.Join(repo2, "x.json"))
	if err != nil || !strings.HasPrefix(string(data), "{") {
		t.Fatalf("json output = %q, %v", data, err)
	}
	pj, err := policy.Load(filepath.Join(repo2, "x.json"))
	if err != nil || !equalPolicy(p, pj) {
		t.Fatalf("yaml %+v != json %+v (%v)", p, pj, err)
	}
}

func equalPolicy(a, b policy.Policy) bool {
	return *a.MinScore == *b.MinScore && slices.Equal(a.Ignore, b.Ignore) && slices.Equal(a.FailOn, b.FailOn)
}

func TestBudgetedRunsDoNotOverlapPrepByDefault(t *testing.T) {
	o, err := parseFlags([]string{"-mutate", "-budget", "960s"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if o.overlapPrep {
		t.Fatal("overlap-prep is on by default: the first ready package, not the cheapest, takes the budget and the others starve")
	}
}
