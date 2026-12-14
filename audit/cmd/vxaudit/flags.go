package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/engine"
	"github.com/versatile-sh/vxc/audit/internal/shard"
	"github.com/versatile-sh/vxc/audit/report"
)

const (
	thoroughOracle    = 50
	defaultProgress   = 10 * time.Second
	defaultAutoBudget = 10 * time.Minute
	autoBudgetOver    = 5000
)

var formats = []string{"pretty", "md", "ai", "json", "text", "sarif", "agent", "junit", "html"}

type options struct {
	allowPartial     bool
	budget           time.Duration
	autoBudget       bool
	includeVendored  bool
	progress         time.Duration
	listMutants      bool
	enumerate        bool
	emitDir          string
	only             map[string]bool
	deadline         time.Time
	mutate           bool
	matrix           bool
	selection        string
	scope            string
	jobs             int
	timeoutFactor    float64
	minTimeout       time.Duration
	maxTimeout       time.Duration
	memoryLimit      string
	out              string
	format           string
	detail           string
	quiet            bool
	keep             bool
	unsafeInPlace    bool
	overlapPrep      bool
	modules          string
	recheck          string
	verdict          string
	verifyStandalone bool
	confirmSurvivors bool
	since            string
	cacheDir         string
	failUnder        float64
	maxSurvived      int
	prune            bool
	pinHistory       int
	oracle           int
	operators        string
	arid             bool
	usdPerMinute     float64
	runs             int
	policyPath       string
	baseline         string
	updateBaseline   bool
	shard            string
	owners           bool
	deterministic    bool
	perf             bool
	perfProve        bool
	scale            bool
	scaleSeed        bool
	scaleOnly        string
	scaleList        bool
	thorough         bool
	level            string
	exclude          stringList
	printConfig      bool
	effective        *effectiveConfig
	tags             string
	typeLoader       string
	builder          string
	env              []string
	setup            string
	patterns         []string
	serial           bool
	eachBuild        bool
	oneBuild         bool
	tracePhases      bool
	cpuProfile       string
}

type envFlag []string

func (e *envFlag) String() string {
	return strings.Join(*e, " ")
}

func (e *envFlag) Set(v string) error {
	if !strings.Contains(v, "=") {
		return fmt.Errorf("-env %q: want KEY=VAL", v)
	}
	*e = append(*e, v)
	return nil
}

func parseFlags(args []string, stderr io.Writer) (options, error) {
	var o options
	fs := flag.NewFlagSet("vxaudit", flag.ContinueOnError)
	fs.SetOutput(stderr)
	bindFlags(fs, &o)
	return finishFlags(fs, &o, args)
}

func bindFlags(fs *flag.FlagSet, o *options) {
	fs.BoolVar(&o.mutate, "mutate", false, "run the weak-oracle mutation pass")
	fs.BoolVar(&o.matrix, "matrix", false, "mutation pass: matrix mode")
	fs.StringVar(&o.selection, "select", "cover", "tests run per mutant: cover or all")
	fs.StringVar(&o.scope, "scope", "module", "tests that check a function: module (every selected package of its module) or package (its own)")
	fs.IntVar(&o.jobs, "j", 0, "parallel mutant jobs (default 0 = auto: at most min(4, GOMAXPROCS), fewer when the tests already use several CPUs); above 1 mutants run in parallel and every kill or timeout that shared the machine is re-run alone, so verdicts differ from -j 1 only inside the flaky residue")
	fs.Float64Var(&o.timeoutFactor, "timeout-factor", 10, "mutant timeout: this multiple of the covering tests' in-process time plus the package overhead")
	fs.DurationVar(&o.maxTimeout, "max-timeout", 0, "upper bound of the mutant timeout, 0 for none")
	fs.StringVar(&o.memoryLimit, "test-memory-limit", "", "resident memory cap of each mutant test run in bytes with an optional K, M or G suffix, such as 2G; a run over it counts as timed out; empty keeps the adaptive default")
	fs.DurationVar(&o.minTimeout, "min-timeout", 500*time.Millisecond, "lower bound of the mutant timeout")
	fs.StringVar(&o.out, "o", "-", "output file, - for stdout")
	fs.StringVar(&o.format, "format", "", "pretty, md, ai, json, sarif, agent, junit or html; text is an alias of pretty; sarif lists findings only (default: pretty on stdout, json in a file)")
	fs.StringVar(&o.detail, "detail", "normal", "verbosity of pretty, md, ai, agent, junit and html: summary (score and counts), normal, or full (adds killed mutants); json and sarif ignore it")
	fs.BoolVar(&o.quiet, "q", false, "print one line, score killed/total survived N, instead of the report")
	fs.StringVar(&o.modules, "modules", "all", "modules to analyze when no package pattern is given: all (the root and every nested module that has tests, each with its own build) or root (only the module of the working directory)")
	fs.StringVar(&o.verdict, "verdict", "exact", "how mutants covered by random or time-based tests are judged: exact (run them; a verdict needs the same outcome in three runs, a mutant whose outcome flips is nondeterministic, excluded from the score, and names the flipping test) or votes (the same runs, a flip is unstable)")
	fs.StringVar(&o.recheck, "recheck", "targeted", "re-run settled mutants and report any whose verdict changes between identical runs as unstable: all (every kill and survivor, exact), targeted (every kill, and only the survivors covered by a nondeterministic test), kills (kills only; faster but not exact) or off (no re-run; fastest but not exact)")
	fs.BoolVar(&o.overlapPrep, "overlap-prep", false, "under -budget, mutate a package as soon as its covering tests are prepared instead of after every package is prepared; the first ready package then runs first whatever its cost, so packages the cost order would reach can starve (needs -mutate)")
	fs.BoolVar(&o.unsafeInPlace, "unsafe-inplace", false, "run mutated tests directly in your checkout instead of in a throwaway overlay; they can modify or delete it")
	fs.BoolVar(&o.keep, "keep", false, "keep the temporary mutant trees")
	fs.Func("only", "run only the mutant at file:line:column:operator, repeatable; every other mutant is reported skipped (needs -mutate)", func(v string) error {
		if o.only == nil {
			o.only = map[string]bool{}
		}
		o.only[v] = true
		return nil
	})
	fs.StringVar(&o.since, "since", "", "mutate only functions changed since this git revision")
	fs.StringVar(&o.cacheDir, "cache", defaultCacheDir(), "mutant result cache directory, empty to disable")
	fs.Float64Var(&o.failUnder, "fail-under", 0, "exit 1 when the mutation score is below this value, 0 to 1 (needs -mutate)")
	fs.IntVar(&o.maxSurvived, "max-survived", -1, "exit 1 when more mutants than this survive, -1 to disable (needs -mutate)")
	fs.BoolVar(&o.allowPartial, "allow-partial", false, "exit 0 even when a package's tests could not be built or run, or a mutant has no verdict (needs -mutate)")
	fs.BoolVar(&o.verifyStandalone, "verify-standalone", false, "report a survivor or uncovered mutant as a compile error when its standalone mutated source does not type-check (needs -mutate)")
	fs.BoolVar(&o.confirmSurvivors, "confirm-survivors", true, "run every survivor once against the whole package test binary before reporting it, so a kill that coverage selection missed is not a false survivor (needs -mutate)")
	fs.StringVar(&o.emitDir, "emit-mutants", "", "write each mutant as a standalone mutated source file into this directory, named by the hash of the mutant key (needs -mutate)")
	fs.StringVar(&o.typeLoader, "type-loader", "go", "how the types of dependencies are found for typed operators: go (export data from go list -export, which compiles every dependency first) or vxc (type-check the dependencies from source, without compiling; needs -mutate)")
	fs.StringVar(&o.builder, "builder", "go", "how the test binaries are compiled: go (go test -c) or native (the vxtest builder: dependencies compiled once in parallel and shared by both builds of a package; any build it cannot do yet runs go test -c; needs -mutate)")
	fs.BoolVar(&o.enumerate, "enumerate", false, "list the mutants from the syntax and one type check, without building or running anything; every mutant is reported skipped (needs -mutate)")
	fs.BoolVar(&o.listMutants, "list-mutants", false, "enumerate the mutants and which ones the tests reach without running any of them: reached mutants are reported skipped, unreached ones not_covered (needs -mutate)")
	fs.DurationVar(&o.budget, "budget", 0, "wall-clock budget of the run, 0 for none (explicit 0 or -level thorough); left unset, a run that plans more than 5000 mutants gets 10m: mutants run by value (changed first, then cheapest), dispatch stops when the next one no longer fits, and the report is written with partial: true and the score over the mutants that ran (needs -mutate)")
	fs.DurationVar(&o.progress, "progress", defaultProgress, "interval of the progress line on stderr (phase, count, mutants planned, elapsed), 0 to disable; -q disables it too (needs -mutate)")
	fs.BoolVar(&o.prune, "prune", false, "prove and report the smallest suite that kills every mutant (needs -mutate)")
	fs.IntVar(&o.pinHistory, "pin-history", 1000, "keep the regression tests that the last N fix commits added or changed in the prune proof, 0 to disable (needs -prune)")
	fs.IntVar(&o.oracle, "oracle", 0, "re-check this many mutant verdicts against a full run, 0 to disable (needs -mutate)")
	fs.StringVar(&o.operators, "operators", engine.DefaultOperators, "mutation operators, comma separated; the default is the union of the gremlins and Gorgon defaults, narrow it to speed up a run; also extreme, cond, boundary, arith, logic, incdec, the go-mutesting classes, or all (needs -mutate)")
	fs.BoolVar(&o.arid, "arid", true, "skip mutants of logging, metrics and panic code and of functions made only of it (needs -mutate)")
	fs.Float64Var(&o.usdPerMinute, "usd-per-minute", 0.008, "CI price in USD per minute (default: GitHub-hosted Linux 2-core list price)")
	fs.IntVar(&o.runs, "runs-per-month", 1000, "CI runs of this suite per month")
	fs.StringVar(&o.policyPath, "policy", "", "alias of -config")
	fs.StringVar(&o.policyPath, "config", "", "config file, YAML or JSON, holding the run settings, the gate and a level (default: .vxaudit.yaml, .vxaudit.yml or .vxaudit.json in the working directory; missing means none; two of them is an error)")
	fs.StringVar(&o.level, "level", "", "aggressiveness preset: quick (changed code against the base branch, core operators, 2m budget, arid on), standard (the defaults) or thorough (all operators, no budget, confirm survivors); an explicit flag beats the config file, which beats the preset (default: standard)")
	fs.Var(&o.exclude, "exclude", "path glob of files left out of mutation and of static findings, relative to the module root, repeatable")
	fs.BoolVar(&o.includeVendored, "include-vendored", false, "also analyze vendored and upstream code: vendor/, internal/upstream/, third_party/ and the lint.exclude globs of vxc.yml, all left out by default")
	fs.BoolVar(&o.printConfig, "print-config", false, "print the effective run settings and gate, with the source of each value, and exit")
	fs.StringVar(&o.baseline, "baseline", "", "baseline file of accepted debt; a missing file means no baseline")
	fs.BoolVar(&o.updateBaseline, "update-baseline", false, "write the baseline: ratchet an existing one, create it when missing (needs -baseline)")
	fs.StringVar(&o.shard, "shard", "", "analyze only shard i/n of the packages, such as 2/5")
	fs.BoolVar(&o.owners, "owners", true, "assign CODEOWNERS owners to findings and mutants")
	fs.BoolVar(&o.deterministic, "deterministic", false, "zero timing and cache fields so two runs on the same inputs are byte-identical")
	fs.BoolVar(&o.perf, "perf", true, "run the static performance rules (VXA200-VXA205) with the smell pass; false disables them")
	fs.BoolVar(&o.scale, "scale", false, "experimental: strict recall 1/23 on real bugs (4 more prove a real quadratic the fix leaves in place); find quadratic loops, repeated work and quadratic accumulation (VXA210-VXA218): candidates, each proven by timing its function at four or more input sizes")
	fs.StringVar(&o.scaleOnly, "scale-only", "", "probe only the candidates whose function name matches this regular expression (needs -scale)")
	fs.BoolVar(&o.scaleList, "scale-list", false, "print the static candidates and stop without probing (needs -scale)")
	fs.BoolVar(&o.scaleSeed, "scale-seed", true, "seed the scale probes with the receiver and arguments captured from the package tests (needs -scale)")
	fs.BoolVar(&o.perfProve, "perf-prove", false, "time every performance patch against its covering tests and report the measured gain")
	fs.StringVar(&o.tags, "tags", "", "build tags, comma separated, passed to every go build, test and list call of the mutation pass (needs -mutate)")
	fs.Var((*envFlag)(&o.env), "env", "KEY=VAL added to the environment of every test run, repeatable (needs -mutate)")
	fs.StringVar(&o.setup, "setup", "", "shell command run once in the root before the baseline: its output is logged, and a failure stops the run (needs -mutate)")
	fs.BoolVar(&o.serial, "serial-builds", false, "build the tests of the next package only after the current one finished its baseline")
	fs.BoolVar(&o.eachBuild, "each-build", false, "compile the test binaries with one go command per package instead of one batch per kind")
	fs.BoolVar(&o.oneBuild, "one-build", false, "refused: the go cover tool ignores the -overlay replacement, so one build would cover and run the unmutated source")
	fs.BoolVar(&o.tracePhases, "trace-phases", false, "print, on stderr, the wall, process count and CPU idle of each phase of the run")
	fs.StringVar(&o.cpuProfile, "cpuprofile", "", "write a CPU profile of the vxaudit process to this file")
	fs.BoolVar(&o.thorough, "thorough", false, "maximum accuracy, slower: sets -mutate, -operators all, -matrix, -prune, -oracle 50 and -perf-prove unless set explicitly")
}

func finishFlags(fs *flag.FlagSet, o *options, args []string) (options, error) {
	if err := fs.Parse(args); err != nil {
		return *o, err
	}
	explicit := explicitFlags(fs)
	if o.thorough {
		applyThorough(o, explicit)
	}
	eff, err := applyRunConfig(fs, o, explicit)
	if err != nil {
		return *o, err
	}
	o.effective = eff
	o.patterns = fs.Args()
	if len(o.patterns) == 0 {
		o.patterns = []string{"./..."}
	}
	return *o, o.validate()
}

func setFlags(fs *flag.FlagSet) map[string]bool {
	set := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
	return set
}

func explicitFlags(fs *flag.FlagSet) map[string]string {
	out := map[string]string{}
	fs.Visit(func(f *flag.Flag) { out[f.Name] = "flag -" + f.Name })
	return out
}

func applyThorough(o *options, set map[string]string) {
	o.mutate = true
	mark := func(name string) bool {
		if _, ok := set[name]; ok {
			return false
		}
		set[name] = "flag -thorough"
		return true
	}
	if mark("perf-prove") {
		o.perfProve = true
	}
	if mark("operators") {
		o.operators = "all"
	}
	if mark("matrix") {
		o.matrix = true
	}
	if mark("prune") {
		o.prune = true
	}
	if mark("oracle") {
		o.oracle = thoroughOracle
	}
}

func (o *options) validate() error {
	if o.selection != "cover" && o.selection != "all" {
		return fmt.Errorf("-select %q: want cover or all", o.selection)
	}
	if o.scope != "module" && o.scope != "package" {
		return fmt.Errorf("-scope %q: want module or package", o.scope)
	}
	if o.verdict != "exact" && o.verdict != "votes" {
		return fmt.Errorf("-verdict %q: want exact or votes", o.verdict)
	}
	if o.recheck != "all" && o.recheck != "targeted" && o.recheck != "kills" && o.recheck != "off" {
		return fmt.Errorf("-recheck %q: want all, targeted, kills or off", o.recheck)
	}
	if o.modules != modulesAll && o.modules != modulesRoot {
		return fmt.Errorf("-modules %q: want all or root", o.modules)
	}
	if o.jobs < 0 {
		return fmt.Errorf("-j %d: want 0 (auto) or more", o.jobs)
	}
	if o.timeoutFactor <= 0 {
		return fmt.Errorf("-timeout-factor %g: want more than 0", o.timeoutFactor)
	}
	if o.usdPerMinute < 0 || o.runs < 0 {
		return fmt.Errorf("-usd-per-minute and -runs-per-month: want 0 or more")
	}
	if err := o.validateGate(); err != nil {
		return err
	}
	if err := o.validateShapes(); err != nil {
		return err
	}
	detail, err := report.ParseDetail(o.detail)
	if err != nil {
		return err
	}
	o.detail = detail
	format, err := resolveFormat(o.format, o.out)
	o.format = format
	return err
}

func (o *options) validateShapes() error {
	if o.updateBaseline && o.baseline == "" {
		return fmt.Errorf("-update-baseline needs -baseline")
	}
	if o.shard != "" {
		if _, _, err := shard.Parse(o.shard); err != nil {
			return err
		}
	}
	return nil
}

func (o *options) validateGate() error {
	if o.failUnder < 0 || o.failUnder > 1 {
		return fmt.Errorf("-fail-under %g: want a score from 0 to 1", o.failUnder)
	}
	if o.maxSurvived < -1 {
		return fmt.Errorf("-max-survived %d: want -1 or more", o.maxSurvived)
	}
	if !o.mutate && (o.failUnder > 0 || o.maxSurvived >= 0) {
		return fmt.Errorf("-fail-under and -max-survived need -mutate")
	}
	if !o.mutate && (o.prune || o.oracle > 0) {
		return fmt.Errorf("-prune and -oracle need -mutate")
	}
	if o.prune && o.selection == "all" {
		return fmt.Errorf("-prune needs -select cover")
	}
	if o.pinHistory < 0 {
		return fmt.Errorf("-pin-history %d: want 0 or more", o.pinHistory)
	}
	if !o.mutate && o.operators != engine.DefaultOperators {
		return fmt.Errorf("-operators needs -mutate")
	}
	if !o.mutate && (o.tags != "" || len(o.env) > 0 || o.setup != "") {
		return fmt.Errorf("-tags, -env and -setup need -mutate")
	}
	if err := engine.ValidateOperators(o.operators); err != nil {
		return fmt.Errorf("-operators: %w", err)
	}
	if o.oracle < 0 {
		return fmt.Errorf("-oracle %d: want 0 or more", o.oracle)
	}
	if o.listMutants && !o.mutate {
		return fmt.Errorf("-list-mutants needs -mutate")
	}
	if o.enumerate && !o.mutate {
		return fmt.Errorf("-enumerate needs -mutate")
	}
	if o.budget < 0 || (o.budget > 0 && !o.mutate) {
		return fmt.Errorf("-budget %s: want 0, or a positive duration with -mutate", o.budget)
	}
	return nil
}

func defaultCacheDir() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "vxaudit")
}

func resolveFormat(format, out string) (string, error) {
	switch {
	case format == "" && out == "-":
		return "pretty", nil
	case format == "":
		return "json", nil
	case !slices.Contains(formats, format):
		return "", fmt.Errorf("-format %q: want pretty, md, ai, json, text, sarif, agent, junit or html", format)
	}
	return format, nil
}
