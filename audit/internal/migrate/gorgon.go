package migrate

import (
	"github.com/versatile-sh/vxc/audit/internal/policy"
	"path/filepath"
	"strconv"
	"strings"
)

type gorgonOp struct {
	name   string
	class  string
	approx string
	reason string
}

type gorgonCategory struct {
	name string
	ops  []gorgonOp
}

var gorgonCategories = []gorgonCategory{
	{"arithmetic", []gorgonOp{{"arithmetic_flip", "arith-flip", "", ""}}},
	{"logical", []gorgonOp{
		{"condition_negation", "cond", "", ""},
		{"negate_condition", "if-negate", "", ""},
		{"logical_operator", "logic", "", ""},
	}},
	{"boundary", []gorgonOp{{"boundary_value", "boundary", "", ""}}},
	{"assignment", []gorgonOp{{"assignment_operator", "invert-assignments,assign-compound", "", ""}}},
	{"function_body", []gorgonOp{{"empty_body", "extreme", "ours replaces return values instead of emptying the body", ""}}},
	{"reference_returns", []gorgonOp{
		{"pointer_returns", "return-zero", "ours returns the zero value of the result type", ""},
		{"slice_returns", "return-zero", "ours returns the zero value of the result type", ""},
		{"map_returns", "return-zero", "ours returns the zero value of the result type", ""},
		{"interface_returns", "return-zero", "ours returns the zero value of the result type", ""},
		{"channel_returns", "return-zero", "ours returns the zero value of the result type", ""},
	}},
	{"switch_mutations", []gorgonOp{
		{"switch_remove_default", "switch-default-removal", "", ""},
		{"swap_case_bodies", "case-body-swap", "", ""},
	}},
	{"zero_value_return", []gorgonOp{
		{"zero_value_return_numeric", "zero-return", "", ""},
		{"zero_value_return_string", "zero-return", "", ""},
		{"zero_value_return_bool", "zero-return", "", ""},
		{"zero_value_return_error", "zero-return", "", ""},
	}},
	{"binary", []gorgonOp{
		{"binary_math", "binary-math", "", ""},
		{"inc_dec_flip", "incdec", "", ""},
		{"sign_toggle", "invert-negatives,unary-plus", "", ""},
	}},
	{"literal", []gorgonOp{
		{"constant_replacement", "const-replacement", "", ""},
		{"variable_replacement", "variable-replacement", "", ""},
	}},
	{"early_return", []gorgonOp{{"early_return_removal", "early-return-removal", "", ""}}},
	{"loop", []gorgonOp{
		{"loop_body_removal", "loop-body-removal", "", ""},
		{"loop_break_first", "loop-break-first", "", ""},
		{"loop_break_removal", "invert-loopctrl", "ours swaps break and continue", ""},
	}},
	{"statement", []gorgonOp{{"defer_removal", "defer-removal", "", ""}}},
	{"conditional_expression", []gorgonOp{
		{"if_condition_true", "if-true", "", ""},
		{"if_condition_false", "if-false", "", ""},
		{"for_condition_true", "for-true", "", ""},
		{"for_condition_false", "loop-condition", "", ""},
	}},
	{"function", []gorgonOp{{"function_call_removal", "call-removal", "", ""}}},
	{"error_handling", []gorgonOp{
		{"nil_check_removal", "nil-check-removal", "", ""},
		{"error_return_nil", "error-return-nil", "", ""},
		{"error_check_removal", "error-check-removal", "", ""},
	}},
	{"concurrency", []gorgonOp{{"goroutine_removal", "goroutine-removal", "", ""}}},
	{"panic_recovery", []gorgonOp{{"panic_removal", "panic-removal", "", ""}}},
}

var gorgonFlags = flagTable{
	"config": {"config", kindValue}, "pkg": {"pkg", kindValue}, "operators": {"operators", kindValue},
	"concurrent": {"concurrent", kindValue}, "threshold": {"threshold", kindValue}, "cache": {"cache", kindBool},
	"dry-run": {"dry_run", kindBool}, "diff": {"diff", kindValue}, "progbar": {"progbar", kindBool},
	"show-killed": {"show_killed", kindBool}, "show-survived": {"show_survived", kindBool},
	"debug": {"debug", kindBool}, "print-ast": {"print_ast", kindBool}, "mem-profile": {"mem_profile", kindValue},
}

var gorgonPeer = &peer{
	name:     "gorgon",
	binaries: []string{"gorgon"},
	files: func(root, _ string) []string {
		var out []string
		for _, n := range []string{"gorgon.yml", "gorgon.yaml", ".gorgon.yml", ".gorgon.yaml"} {
			out = append(out, filepath.Join(root, n))
		}
		return existing(out)
	},
	fromFile: func(src string, data []byte) ([]setting, error) { return fileSettings(src, data, "") },
	fromEnv:  func([]string) []setting { return nil },
	parseArgs: func(args []string, source string) ([]setting, bool) {
		sets, pos := parseFlags(args, gorgonFlags, source)
		for _, s := range sets {
			if s.key == "print_ast" {
				return nil, false
			}
		}
		for _, p := range pos {
			sets = append(sets, setting{key: "arg", values: []string{p}, source: source})
		}
		return sets, true
	},
	configFlag: "config",
	newT:       func(r *recorder) translator { return newGorgon(r) },
}

var gorgonDefaults = map[string]string{
	"sub_config_mode": "merge", "violation_mode": "fail", "chunk_large_files": "true",
}

var gorgonGapReasons = map[string]string{
	"progbar":                "no progress bar setting",
	"debug":                  "no debug output file",
	"show_killed":            "killed mutants are not listed with test attribution",
	"unit_tests_enabled":     "no switch to skip the unit tests",
	"tests":                  "no explicit test selection list",
	"include":                "no include list; narrow the package patterns instead",
	"skip_func":              "no per-function skip list",
	"go_version":             "no Go version override",
	"chunk_large_files":      "no chunking setting for large files",
	"sub_config_mode":        "no per-directory sub-configs",
	"threshold_inherit":      "no per-directory sub-configs",
	"violation_mode":         "no org-policy violation mode",
	"cpu_profile":            "no CPU profile output",
	"mem_profile":            "no heap profile output",
	"badge":                  "no badge generation",
	"dir_rules":              "no per-directory operator rules",
	"baseline.tolerance":     "no tolerance on the baseline ratchet",
	"external_suites":        "no external test suites",
	"external_suites.suites": "no external test suites",
}

type gorgonT struct {
	rec      *recorder
	p        *plan
	ops      []string
	opSrc    string
	opsSet   bool
	outputs  int
	baseline setting
	line     bool
	external bool
	suppress setting
	base     string
}

func newGorgon(r *recorder) *gorgonT {
	return &gorgonT{rec: r, p: &plan{}}
}

func (g *gorgonT) current() *plan { return g.p }

func (g *gorgonT) fork() translator {
	c := *g
	c.p = g.p.clone()
	c.line, c.opsSet, c.outputs = true, false, 0
	c.ops = append([]string(nil), g.ops...)
	return &c
}

func (g *gorgonT) apply(s setting) {
	r, p := g.rec, g.p
	switch s.key {
	case "operators":
		g.ops, g.opSrc, g.opsSet = expandGorgonOps(s.values), s.source, true
	case "threshold":
		g.threshold(s)
	case "concurrent":
		g.concurrent(s)
	case "cache":
		g.cache(s)
	case "diff":
		g.diff(s)
	case "build_tags":
		p.tags = strings.Join(s.values, ",")
		r.exact(s, "-tags "+p.tags)
	case "exclude", "skip":
		g.ignores(s)
	case "outputs":
		g.outputsList(s)
	case "baseline.no_regression":
		g.noRegression(s)
	case "baseline.file":
		g.baseline = s
	case "baseline.save":
		g.save(s)
	case "show_survived":
		g.survivors(s)
	case "dry_run":
		gapIfTrue(r, s, "no flag lists mutants without running their tests")
	case "arg", "pkg":
		g.pattern(s)
	case "config":
		return
	case "suppress":
		g.suppress = s
	case "base":
		g.base = s.first()
		if g.base == "" {
			r.add(s.label(), "-", Exact, "unset: nothing to map", s.source)
		} else {
			r.add(s.label(), "-", Exact, "project root of the suppress locations", s.source)
		}
	case "external_suites.enabled":
		g.external = s.truth()
		gapIfTrue(r, s, "no external test suites")
	default:
		g.other(s)
	}
}

func (g *gorgonT) other(s setting) {
	if strings.HasPrefix(s.key, "external_suites.") {
		if g.external {
			g.rec.gap(s, "no external test suites")
		} else {
			g.rec.add(s.label(), "-", Exact, "external suites are disabled", s.source)
		}
		return
	}
	reason, known := gorgonGapReasons[s.key]
	switch {
	case !known:
		g.rec.gap(s, "unknown gorgon setting, not translated")
	case gorgonDefaults[s.key] != "" && len(s.values) == 1 && s.values[0] == gorgonDefaults[s.key]:
		g.rec.add(s.label(), "-", Exact, "the peer default: nothing to map", s.source)
	case s.key == "progbar" || s.key == "debug" || s.key == "show_killed":
		gapIfTrue(g.rec, s, reason)
	default:
		gapIfSet(g.rec, s, reason)
	}
}

func (g *gorgonT) threshold(s setting) {
	v, ok := s.number()
	switch {
	case !ok || v < 0 || v > 100:
		g.rec.gap(s, "not a percent from 0 to 100")
	case v == 0:
		g.rec.add(s.label(), "-", Exact, "0 means no gate", s.source)
	default:
		score := percentToScore(v)
		reason := "both tools count killed over total mutants by their own classification rules; Gorgon counts any failing run as a kill, vxaudit only a verified one, so calibrate: run vxaudit -mutate -update-baseline once and use that score as the threshold"
		if g.line {
			g.p.flagScore = &score
			g.rec.approx(s, "-fail-under "+fmtFloat(score), reason)
			return
		}
		g.p.minScore = &score
		g.rec.approx(s, "min_score "+fmtFloat(score), reason)
	}
}

func (g *gorgonT) concurrent(s setting) {
	v := strings.TrimSpace(s.first())
	switch v {
	case "half":
		g.rec.add(s.label(), "-j (default)", Exact, "our default is half the CPUs", s.source)
	case "all":
		g.rec.approx(s, "-j (default)", "the peer uses every CPU; ours defaults to half, so pass -j by hand to match")
	default:
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			g.rec.gap(s, "not all, half or a positive number")
			return
		}
		g.p.jobs = n
		g.rec.exact(s, "-j "+v)
	}
}

func (g *gorgonT) cache(s setting) {
	if s.truth() {
		g.rec.add(s.label(), "-cache (default)", Exact, "our cache is on by default", s.source)
		return
	}
	empty := ""
	g.p.cache = &empty
	g.rec.exact(s, "-cache=")
}

func (g *gorgonT) diff(s setting) {
	ref := strings.TrimSpace(s.first())
	switch {
	case ref == "":
		g.rec.add(s.label(), "-", Exact, "unset", s.source)
	case strings.HasSuffix(ref, ".patch") || strings.HasSuffix(ref, ".diff"):
		g.rec.gap(s, "no patch file input; give a git revision")
	default:
		g.p.since = ref
		g.rec.exact(s, "-since "+ref)
	}
}

func (g *gorgonT) ignores(s setting) {
	for _, pat := range s.values {
		one := setting{key: s.key, values: []string{pat}, source: s.source}
		glob := globIsPattern(pat)
		g.p.addIgnore(glob, "migrated from gorgon "+s.key)
		g.rec.approx(one, "ignore path "+glob, "a waiver silences the matching mutants and findings; the peer never generates them")
	}
	if len(s.values) == 0 {
		g.rec.add(s.label(), "-", Exact, "empty list", s.source)
	}
}

var gorgonFormats = map[string]string{"textfile": "pretty", "json": "json", "sarif": "sarif"}

func (g *gorgonT) outputsList(s setting) {
	if len(s.values) == 0 {
		g.rec.add(s.label(), "-", Exact, "empty list", s.source)
		return
	}
	for _, v := range s.values {
		kind, file, _ := strings.Cut(v, ":")
		one := setting{key: s.key, values: []string{v}, source: s.source}
		format, ok := gorgonFormats[kind]
		switch {
		case !ok:
			g.rec.gap(one, "no "+kind+" report format")
		case g.outputs > 0:
			g.rec.gap(one, "one report file per run; run again for another format")
		default:
			g.outputs++
			g.p.format, g.p.out = format, file
			g.rec.approx(one, "-format "+format+" -o "+file, "the report schema is ours, not the peer's")
		}
	}
}

func (g *gorgonT) noRegression(s setting) {
	if !s.truth() {
		g.rec.add(s.label(), "-", Exact, "off: nothing to map", s.source)
		return
	}
	file := ".gorgon-baseline.json"
	if g.baseline.source != "" {
		file = g.baseline.first()
	}
	g.p.baseline = file
	g.rec.approx(s, "-baseline "+file, "our baseline is a ratchet of accepted findings; create it once with -update-baseline")
}

func (g *gorgonT) save(s setting) {
	gapIfTrue(g.rec, s, "re-baseline with -update-baseline by hand")
}

func (g *gorgonT) survivors(s setting) {
	if s.truth() {
		g.rec.approx(s, "-", "the report always lists survivors")
		return
	}
	g.rec.add(s.label(), "-", Exact, "off: nothing to map", s.source)
}

func (g *gorgonT) pattern(s setting) {
	pat := strings.TrimSpace(s.first())
	if pat == "" {
		return
	}
	if !strings.HasSuffix(pat, "...") && !strings.HasSuffix(pat, ".go") {
		pat = strings.TrimSuffix(pat, "/") + "/..."
	}
	g.p.patterns = append(g.p.patterns, pat)
	g.rec.approx(s, pat, "the peer takes a directory; ours takes a package pattern")
}

func expandGorgonOps(values []string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(n string) {
		if !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	for _, v := range values {
		for _, name := range strings.Split(v, ",") {
			name = strings.TrimSpace(name)
			switch name {
			case "":
			case "all":
				for _, c := range gorgonCategories {
					for _, o := range c.ops {
						add(o.name)
					}
				}
			default:
				addCategory(name, add)
			}
		}
	}
	return out
}

func addCategory(name string, add func(string)) {
	for _, c := range gorgonCategories {
		if c.name == name {
			for _, o := range c.ops {
				add(o.name)
			}
			return
		}
	}
	add(name)
}

func gorgonOpByName(name string) (gorgonOp, bool) {
	for _, c := range gorgonCategories {
		for _, o := range c.ops {
			if o.name == name {
				return o, true
			}
		}
	}
	return gorgonOp{}, false
}

func (g *gorgonT) finish(base, _ bool) {
	if base {
		g.carrySuppress()
	}
	g.p.operators = map[string]bool{}
	names, src, emit := g.ops, g.opSrc, g.opsSet
	if !g.opsSet && len(g.ops) == 0 {
		names, src, emit = expandGorgonOps([]string{"all"}), "default", base
	}
	for _, n := range names {
		op, known := gorgonOpByName(n)
		if known && op.class != "" {
			for _, c := range strings.Split(op.class, ",") {
				g.p.addOperator(c)
			}
		}
		if emit {
			g.opRow(n, op, known, src)
		}
	}
}

func (g *gorgonT) opRow(name string, op gorgonOp, known bool, src string) {
	label := "operators: " + name
	switch {
	case !known:
		g.rec.add(label, "-", Unsupported, "unknown gorgon operator, not translated", src)
	case op.class == "":
		g.rec.add(label, "-", Unsupported, op.reason, src)
	case op.approx != "":
		g.rec.add(label, "-operators "+op.class, Approximate, op.approx, src)
	default:
		g.rec.add(label, "-operators "+op.class, Exact, "", src)
	}
}

func encodeSuppress(entries []SuppressEntry) []string {
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		out = append(out, e.Location+"\t"+strings.Join(e.Operators, ","))
	}
	return out
}

func (g *gorgonT) carrySuppress() {
	s := g.suppress
	if len(s.values) == 0 {
		if s.key != "" {
			g.rec.add(s.label(), "-", Exact, "empty list", s.source)
		}
		return
	}
	for _, v := range s.values {
		loc, ops, _ := strings.Cut(v, "\t")
		one := setting{key: s.key, values: []string{loc}, source: s.source}
		cut := strings.LastIndex(loc, ":")
		line, err := strconv.Atoi(strings.TrimSpace(loc[cut+1:]))
		if cut < 0 || err != nil {
			g.rec.gap(one, "the peer skips a location that is not file:line")
			continue
		}
		path := filepath.ToSlash(loc[:cut])
		if g.base != "" && !filepath.IsAbs(path) {
			path = filepath.ToSlash(filepath.Join(g.base, path))
		}
		g.suppressWaivers(one, path, line, ops)
	}
}

func (g *gorgonT) suppressWaivers(one setting, path string, line int, ops string) {
	const reason = "a waiver silences the matching mutants after the run; the peer never generates them"
	base := policy.Waiver{Path: path, Line: line, Reason: "migrated from gorgon suppress"}
	if ops == "" {
		g.p.addWaiver(base)
		g.rec.approx(one, "ignore path "+path+" line "+strconv.Itoa(line), reason)
		return
	}
	for _, op := range strings.Split(ops, ",") {
		name, col, _ := strings.Cut(strings.TrimSpace(op), ":")
		known, ok := gorgonOpByName(name)
		if name == "" || !ok || known.class == "" {
			g.rec.gap(setting{key: one.key, values: []string{one.values[0] + " " + op}, source: one.source}, "no equivalent for the operator "+name)
			continue
		}
		for _, class := range strings.Split(known.class, ",") {
			w := base
			w.Operator = class
			w.Column, _ = strconv.Atoi(col)
			g.p.addWaiver(w)
		}
		g.rec.approx(setting{key: one.key, values: []string{one.values[0] + " " + op}, source: one.source}, "ignore path "+path+" line "+strconv.Itoa(line)+" operator "+known.class, reason)
	}
}
