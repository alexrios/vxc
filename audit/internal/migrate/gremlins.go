package migrate

import (
	"path/filepath"
	"strconv"
	"strings"
)

type gremlinsOp struct {
	name    string
	enabled bool
	class   string
	reason  string
}

var gremlinsOps = []gremlinsOp{
	{"arithmetic-base", true, "arith", ""},
	{"conditionals-boundary", true, "boundary", ""},
	{"conditionals-negation", true, "cond", ""},
	{"increment-decrement", true, "incdec", ""},
	{"invert-assignments", false, "invert-assignments", ""},
	{"invert-bitwise", false, "invert-bitwise", ""},
	{"invert-bwassign", false, "invert-bwassign", ""},
	{"invert-logical", false, "logic", ""},
	{"invert-loopctrl", false, "invert-loopctrl", ""},
	{"invert-negatives", true, "invert-negatives", ""},
	{"remove-self-assignments", false, "remove-self-assignments", ""},
}

var gremlinsKeys = []string{
	"silent", "cache-dir", "unleash.dry-run", "unleash.output-statuses", "unleash.output", "unleash.ci-output",
	"unleash.tags", "unleash.coverpkg", "unleash.coverage-profile", "unleash.coverage-elapsed",
	"unleash.coverage-profile-out", "unleash.workers", "unleash.test-cpu", "unleash.timeout-coefficient",
	"unleash.test-memory-limit", "unleash.timeout-min", "unleash.timeout-max", "unleash.compile-allowance",
	"unleash.retry-timed-out", "unleash.integration", "unleash.cross-package", "unleash.test-selection",
	"unleash.map-workers", "unleash.fail-on", "unleash.confirm-kills", "unleash.exclude-files", "unleash.diff",
	"unleash.threshold.efficacy", "unleash.threshold.mutant-coverage", "unleash.threshold.min-mutants",
	"unleash.output-diff-statuses", "unleash.mutant", "unleash.cache-dir", "unleash.cache-salt",
	"unleash.cache-env-ignore",
}

var gremlinsGlobalFlags = flagTable{
	"s": {"silent", kindBool}, "silent": {"silent", kindBool}, "config": {"config", kindValue},
}

var gremlinsFlags = buildGremlinsFlags()

func buildGremlinsFlags() flagTable {
	t := flagTable{}
	value := func(name, key string, short ...string) {
		t[name] = flagSpec{key, kindValue}
		for _, s := range short {
			t[s] = flagSpec{key, kindValue}
		}
	}
	boolean := func(name, key string, short ...string) {
		t[name] = flagSpec{key, kindBool}
		for _, s := range short {
			t[s] = flagSpec{key, kindBool}
		}
	}
	for k, v := range gremlinsGlobalFlags {
		t[k] = v
	}
	value("tags", "unleash.tags", "t")
	value("diff", "unleash.diff", "D")
	value("output", "unleash.output", "o")
	value("output-statuses", "unleash.output-statuses", "S")
	value("exclude-files", "unleash.exclude-files", "E")
	boolean("dry-run", "unleash.dry-run", "d")
	boolean("integration", "unleash.integration", "i")
	for _, n := range []string{"output-diff-statuses", "coverpkg", "coverage-profile", "coverage-profile-out", "coverage-elapsed", "ci-output", "workers", "test-cpu", "timeout-coefficient", "test-memory-limit", "fail-on", "confirm-kills", "map-workers", "mutant", "cache-dir", "cache-salt", "cache-env-ignore", "timeout-min", "timeout-max", "compile-allowance"} {
		value(n, "unleash."+n)
	}
	value("threshold-efficacy", "unleash.threshold.efficacy")
	value("threshold-mcover", "unleash.threshold.mutant-coverage")
	for _, n := range []string{"cross-package", "test-selection", "retry-timed-out"} {
		boolean(n, "unleash."+n)
	}
	for _, op := range gremlinsOps {
		boolean(op.name, "mutants."+op.name+".enabled")
	}
	return t
}

var gremlinsPeer = &peer{
	name:     "gremlins",
	binaries: []string{"gremlins"},
	files:    gremlinsFiles,
	fromFile: func(src string, data []byte) ([]setting, error) { return fileSettings(src, data, "") },
	fromEnv:  gremlinsEnv,
	parseArgs: func(args []string, source string) ([]setting, bool) {
		global := 0
		for global < len(args) && strings.HasPrefix(args[global], "-") {
			global++
		}
		if global >= len(args) || args[global] != "unleash" {
			return nil, false
		}
		pre, _ := parseFlags(args[:global], gremlinsGlobalFlags, source)
		sets, pos := parseFlags(args[global+1:], gremlinsFlags, source)
		sets = append(pre, sets...)
		for _, p := range pos {
			sets = append(sets, setting{key: "arg", values: []string{p}, source: source})
		}
		return sets, true
	},
	configFlag: "config",
	newT:       func(r *recorder) translator { return newGremlins(r) },
}

func gremlinsFiles(root, home string) []string {
	var out []string
	if home != "" {
		out = append(out,
			filepath.Join(home, ".gremlins.yaml"), filepath.Join(home, ".gremlins.yml"),
			filepath.Join(home, ".gremlins", ".gremlins.yaml"),
			filepath.Join(home, ".config", "gremlins", "gremlins", ".gremlins.yaml"),
			filepath.Join(home, ".config", "gremlins", ".gremlins.yaml"),
			filepath.Join(home, ".config", "gremlins", "gremlins.yaml"))
	}
	for _, n := range []string{".gremlins.yaml", ".gremlins.yml", "gremlins.yaml", "gremlins.yml"} {
		out = append(out, filepath.Join(root, n))
	}
	return existing(out)
}

func gremlinsEnvKey(name string) string {
	rep := strings.NewReplacer(".", "_", "-", "_")
	keys := append([]string(nil), gremlinsKeys...)
	for _, op := range gremlinsOps {
		keys = append(keys, "mutants."+op.name+".enabled")
	}
	for _, k := range keys {
		if "GREMLINS_"+strings.ToUpper(rep.Replace(k)) == name {
			return k
		}
	}
	return "env:" + name
}

func gremlinsEnv(env []string) []setting {
	var out []setting
	for _, kv := range env {
		name, val, ok := strings.Cut(kv, "=")
		if !ok || !strings.HasPrefix(name, "GREMLINS_") {
			continue
		}
		key := gremlinsEnvKey(name)
		out = append(out, setting{key: key, values: splitList(key, val), source: "env " + name})
	}
	return out
}

func splitList(key, val string) []string {
	if key == "unleash.exclude-files" {
		return strings.Split(val, ",")
	}
	return []string{val}
}

type gremlinsT struct {
	rec      *recorder
	p        *plan
	ops      map[string]bool
	explicit map[string]string
	set      map[string]bool
	line     bool
	base     *plan
}

func newGremlins(r *recorder) *gremlinsT {
	g := &gremlinsT{rec: r, p: &plan{}, ops: map[string]bool{}, explicit: map[string]string{}, set: map[string]bool{}}
	for _, op := range gremlinsOps {
		g.ops[op.name] = op.enabled
	}
	return g
}

func (g *gremlinsT) current() *plan { return g.p }

func (g *gremlinsT) fork() translator {
	c := &gremlinsT{rec: g.rec, p: g.p.clone(), ops: map[string]bool{}, explicit: map[string]string{}, set: map[string]bool{}, line: true, base: g.p}
	for k, v := range g.ops {
		c.ops[k] = v
	}
	return c
}

func (g *gremlinsT) apply(s setting) {
	g.set[s.key] = true
	if strings.HasPrefix(s.key, "mutants.") && strings.HasSuffix(s.key, ".enabled") {
		name := strings.TrimSuffix(strings.TrimPrefix(s.key, "mutants."), ".enabled")
		if _, ok := g.ops[name]; ok {
			g.ops[name] = s.truth()
			g.explicit[name] = s.source
			return
		}
	}
	if strings.HasPrefix(s.key, "unleash.threshold.packages") {
		g.rec.gap(s, "no per-package score thresholds")
		return
	}
	g.applyUnleash(s)
}

func (g *gremlinsT) applyUnleash(s setting) {
	r, p := g.rec, g.p
	switch s.key {
	case "unleash.tags":
		p.tags = strings.Join(s.values, ",")
		r.exact(s, "-tags "+p.tags)
	case "unleash.workers":
		g.count(s, func(n int) { p.jobs = n }, "-j")
	case "unleash.test-cpu":
		g.testCPU(s)
	case "unleash.timeout-coefficient":
		g.timeoutFactor(s)
	case "unleash.timeout-max":
		g.durationFlag(s, "-max-timeout", func(v string) { p.maxTimeout = v })
	case "unleash.test-memory-limit":
		if v := strings.TrimSpace(s.first()); v == "" || v == "0" {
			g.rec.add(s.label(), "-test-memory-limit (default)", Exact, "unset", s.source)
		} else {
			p.memoryLimit = v
			g.rec.exact(s, "-test-memory-limit "+v)
		}
	case "unleash.timeout-min":
		g.durationFlag(s, "-min-timeout", func(v string) { p.minTimeout = v })
	case "unleash.integration":
		g.integration(s)
	case "unleash.test-selection":
		g.testSelection(s)
	case "unleash.cross-package":
		g.crossPackage(s)
	case "unleash.diff":
		g.diff(s)
	case "unleash.output":
		g.output(s)
	case "unleash.threshold.efficacy":
		g.efficacy(s)
	case "unleash.threshold.mutant-coverage":
		g.mutantCoverage(s)
	case "unleash.exclude-files":
		g.excludeFiles(s)
	case "cache-dir", "unleash.cache-dir":
		dir := s.first()
		p.cache = &dir
		r.exact(s, "-cache "+dir)
	case "arg":
		g.pattern(s)
	case "unleash.dry-run":
		gapIfTrue(r, s, "no flag lists mutants without running their tests")
	case "unleash.retry-timed-out":
		gapIfTrue(r, s, "timed-out mutants are not retried")
	default:
		g.otherGap(s)
	}
}

var gremlinsGapReasons = map[string]string{
	"silent":                        "no flag suppresses the report output",
	"unleash.output-statuses":       "no filter on which mutant statuses are printed",
	"unleash.output-diff-statuses":  "no diff printing per mutant status",
	"unleash.ci-output":             "no key=value output file for CI actions",
	"unleash.coverpkg":              "no custom cover package list",
	"unleash.coverage-profile":      "no reuse of a precomputed coverage profile",
	"unleash.coverage-profile-out":  "no export of the coverage profile",
	"unleash.coverage-elapsed":      "no reuse of a precomputed coverage profile",
	"unleash.compile-allowance":     "no separate build allowance on the mutant timeout",
	"unleash.map-workers":           "no parallel test mapping setting",
	"unleash.fail-on":               "no gate on timed-out, errored or flaky mutants",
	"unleash.confirm-kills":         "no repeated runs to confirm a kill",
	"unleash.mutant":                "no run of a single mutant by id",
	"unleash.cache-salt":            "no salt for the verdict cache key",
	"unleash.cache-env-ignore":      "no environment exclusions for the verdict cache key",
	"unleash.threshold.min-mutants": "no minimum mutant count before thresholds apply",
}

func (g *gremlinsT) otherGap(s setting) {
	reason, known := gremlinsGapReasons[s.key]
	if !known {
		g.rec.gap(s, "unknown gremlins setting, not translated")
		return
	}
	if s.key == "silent" {
		gapIfTrue(g.rec, s, reason)
		return
	}
	gapIfSet(g.rec, s, reason)
}

func (g *gremlinsT) count(s setting, assign func(int), flag string) {
	n, err := strconv.Atoi(strings.TrimSpace(s.first()))
	switch {
	case err != nil || n < 0:
		g.rec.gap(s, "not a whole number")
	case n == 0:
		g.rec.add(s.label(), flag+" (default)", Exact, "0 means the peer default; ours applies its own default", s.source)
	default:
		assign(n)
		g.rec.exact(s, flag+" "+strconv.Itoa(n))
	}
}

func (g *gremlinsT) testCPU(s setting) {
	n, err := strconv.Atoi(strings.TrimSpace(s.first()))
	if err != nil || n < 0 {
		g.rec.gap(s, "not a whole number")
		return
	}
	if n == 0 {
		g.rec.add(s.label(), "-", Exact, "0 means no limit", s.source)
		return
	}
	g.p.env = append(g.p.env, "GOMAXPROCS="+strconv.Itoa(n))
	g.rec.approx(s, "-env GOMAXPROCS="+strconv.Itoa(n), "the peer passes go test -cpu; GOMAXPROCS bounds the same parallelism")
}

func (g *gremlinsT) timeoutFactor(s setting) {
	f, ok := s.number()
	switch {
	case !ok || f < 0:
		g.rec.gap(s, "not a number")
	case f == 0:
		g.rec.add(s.label(), "-timeout-factor (default)", Exact, "0 means the peer default", s.source)
	default:
		g.p.timeoutFactor = f
		g.rec.approx(s, "-timeout-factor "+fmtFloat(f), "the peer multiplies the coverage run time; ours multiplies the covering tests' time plus package overhead")
	}
}

func (g *gremlinsT) durationFlag(s setting, flag string, assign func(string)) {
	v := strings.TrimSpace(s.first())
	if v == "" || v == "0" || v == "0s" {
		g.rec.add(s.label(), flag+" (default)", Exact, "unset", s.source)
		return
	}
	assign(v)
	g.rec.exact(s, flag+" "+v)
}

func (g *gremlinsT) integration(s setting) {
	if !s.truth() {
		g.rec.add(s.label(), "-", Exact, "off: nothing to map", s.source)
		return
	}
	g.p.selectMode = "all"
	g.rec.exact(s, "-select all")
}

func (g *gremlinsT) testSelection(s setting) {
	if !s.truth() {
		g.rec.add(s.label(), "-select cover", Approximate, "ours always runs the covering tests; the peer without selection runs the whole package", s.source)
		return
	}
	g.p.selectMode = "cover"
	g.rec.exact(s, "-select cover")
}

func (g *gremlinsT) crossPackage(s setting) {
	if s.truth() {
		g.p.scope = "module"
		g.rec.approx(s, "-scope module", "the peer adds only dependents of the mutated package; ours runs every selected package of the module")
		return
	}
	g.p.scope = "package"
	g.rec.exact(s, "-scope package")
}

func (g *gremlinsT) diff(s setting) {
	ref := strings.TrimSpace(s.first())
	if ref == "" {
		g.rec.add(s.label(), "-", Exact, "unset", s.source)
		return
	}
	g.p.since = ref
	g.rec.exact(s, "-since "+ref)
}

func (g *gremlinsT) output(s setting) {
	out := strings.TrimSpace(s.first())
	if out == "" {
		g.rec.add(s.label(), "-", Exact, "unset", s.source)
		return
	}
	g.p.format, g.p.out = "json", out
	g.rec.approx(s, "-format json -o "+out, "the report schema is ours, not the peer's JSON")
}

func (g *gremlinsT) efficacy(s setting) {
	v, ok := s.number()
	switch {
	case !ok || v < 0 || v > 100:
		g.rec.gap(s, "not a percent from 0 to 100")
		return
	case v == 0:
		g.rec.add(s.label(), "-", Exact, "0 means no gate", s.source)
		return
	}
	g.setScore(s, percentToScore(v))
}

func (g *gremlinsT) setScore(s setting, score float64) {
	reason := "efficacy is killed/(killed+lived); our score is killed/(killed+survived), classified by our own rules; we count a kill only when a test fails on the mutant, so calibrate: run vxaudit -mutate -update-baseline once and use that score as the threshold"
	if g.line {
		g.p.flagScore = &score
		if g.base != nil && g.base.minScore != nil && *g.base.minScore > score {
			reason += "; the stricter min_score from the config file still applies"
		}
		g.rec.approx(s, "-fail-under "+fmtFloat(score), reason)
		return
	}
	g.p.minScore = &score
	g.rec.approx(s, "min_score "+fmtFloat(score), reason)
}

func (g *gremlinsT) mutantCoverage(s setting) {
	v, ok := s.number()
	if ok && v == 0 {
		g.rec.add(s.label(), "-", Exact, "0 means no gate", s.source)
		return
	}
	g.rec.gap(s, "no gate on the share of mutants covered by tests")
}

func (g *gremlinsT) excludeFiles(s setting) {
	if len(s.values) == 0 {
		g.rec.add(s.label(), "-", Exact, "unset", s.source)
		return
	}
	for _, re := range s.values {
		one := setting{key: s.key, values: []string{re}, source: s.source}
		glob, ok := regexToGlob(re)
		if !ok {
			g.rec.gap(one, "the pattern is a full regular expression; waivers take globs")
			continue
		}
		g.p.addIgnore(glob, "migrated from gremlins exclude-files")
		g.rec.approx(one, "ignore path "+glob, "a waiver silences the matching mutants and findings; the peer never generates them")
	}
}

func (g *gremlinsT) pattern(s setting) {
	pat := strings.TrimSpace(s.first())
	if pat == "" {
		return
	}
	if strings.HasSuffix(pat, "...") {
		g.p.patterns = append(g.p.patterns, pat)
		g.rec.exact(s, pat)
		return
	}
	dir := strings.TrimSuffix(pat, "/")
	g.p.patterns = append(g.p.patterns, dir+"/...")
	g.rec.approx(s, dir+"/...", "the peer takes a directory; ours takes a package pattern")
}

func (g *gremlinsT) finish(base, _ bool) {
	g.p.operators = map[string]bool{}
	for _, op := range gremlinsOps {
		on := g.ops[op.name]
		if on && op.class != "" {
			g.p.addOperator(op.class)
		}
		if base || g.explicit[op.name] != "" {
			g.operatorRow(op, on)
		}
	}
	if !base {
		return
	}
	if !g.set["unleash.cross-package"] {
		g.p.scope = "package"
		g.rec.add("unleash.cross-package (default false)", "-scope package", Exact, "", "default")
	}
	if !g.set["unleash.test-selection"] && !g.set["unleash.integration"] {
		g.rec.add("unleash.test-selection (default false)", "-select cover", Approximate, "ours always runs the covering tests; the peer without selection runs the whole package", "default")
	}
}

func (g *gremlinsT) operatorRow(op gremlinsOp, on bool) {
	src := g.explicit[op.name]
	if src == "" {
		src = "default"
	}
	label := "mutants." + op.name + ".enabled=" + strconv.FormatBool(on)
	switch {
	case !on:
		g.rec.add(label, "-", Exact, "disabled: nothing to map", src)
	case op.class != "":
		g.rec.add(label, "-operators "+op.class, Exact, "", src)
	default:
		g.rec.add(label, "-", Unsupported, op.reason, src)
	}
}
