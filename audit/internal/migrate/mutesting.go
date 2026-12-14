package migrate

import (
	"path/filepath"
	"strconv"
	"strings"
)

type mutator struct {
	name    string
	classes []string
	approx  string
	reason  string
}

var mutesters = []mutator{
	{name: "arithmetic/assign_invert", classes: []string{"invert-assignments"}},
	{name: "arithmetic/assignment", classes: []string{"invert-assignments", "remove-self-assignments"}, approx: "the peer's assignment swap maps onto our assignment inversion and self-assignment removal"},
	{name: "arithmetic/base", classes: []string{"arith"}},
	{name: "arithmetic/bitwise", classes: []string{"invert-bitwise"}},
	{name: "branch/case", classes: []string{"branch-case"}},
	{name: "branch/else", classes: []string{"branch-else"}},
	{name: "branch/if", classes: []string{"branch-if"}},
	{name: "conditional/negated", classes: []string{"cond"}},
	{name: "expression/comparison", classes: []string{"boundary"}},
	{name: "expression/remove", classes: []string{"expression-remove"}},
	{name: "loop/break", classes: []string{"invert-loopctrl"}},
	{name: "loop/condition", classes: []string{"loop-condition"}},
	{name: "loop/range_break", classes: []string{"loop-break"}},
	{name: "numbers/decrementer", classes: []string{"numbers-decrementer"}},
	{name: "numbers/incrementer", classes: []string{"numbers-incrementer"}},
	{name: "statement/remove", classes: []string{"statement-remove"}},
}

var mutestingFlags = flagTable{
	"disable": {"disable", kindValue}, "blacklist": {"blacklist", kindValue}, "exec": {"exec", kindValue},
	"no-exec": {"no-exec", kindBool}, "exec-timeout": {"exec-timeout", kindValue},
	"do-not-remove-tmp-folder": {"do-not-remove-tmp-folder", kindBool}, "match": {"match", kindValue},
	"test-recursive": {"test-recursive", kindBool}, "debug": {"debug", kindBool}, "verbose": {"verbose", kindBool},
	"config": {"config", kindValue}, "html-output": {"html-output", kindBool},
	"help": {"help", kindBool}, "list-files": {"list-files", kindBool}, "print-ast": {"print-ast", kindBool},
	"list-mutators": {"list-mutators", kindBool},
}

var mutestingNonRun = map[string]bool{"help": true, "list-files": true, "print-ast": true, "list-mutators": true}

var mutestingPeer = &peer{
	name:     "go-mutesting",
	binaries: []string{"go-mutesting"},
	files: func(root, _ string) []string {
		var out []string
		for _, n := range []string{".go-mutesting.yml", ".go-mutesting.yaml", "go-mutesting.yml", "go-mutesting.yaml", "mutesting.yml", "mutesting.yaml"} {
			out = append(out, filepath.Join(root, n))
		}
		return existing(out)
	},
	fromFile: func(src string, data []byte) ([]setting, error) { return fileSettings(src, data, "config:") },
	fromEnv:  func([]string) []setting { return nil },
	parseArgs: func(args []string, source string) ([]setting, bool) {
		sets, pos := parseFlags(args, mutestingFlags, source)
		for _, s := range sets {
			if mutestingNonRun[s.key] {
				return nil, false
			}
		}
		for _, p := range pos {
			sets = append(sets, setting{key: "arg", values: []string{p}, source: source})
		}
		return sets, true
	},
	configFlag: "config",
	newT:       func(r *recorder) translator { return newMutesting(r) },
}

type mutestingT struct {
	rec      *recorder
	p        *plan
	disabled []setting
	line     bool
}

func newMutesting(r *recorder) *mutestingT {
	return &mutestingT{rec: r, p: &plan{}}
}

func (m *mutestingT) current() *plan { return m.p }

func (m *mutestingT) fork() translator {
	return &mutestingT{rec: m.rec, p: m.p.clone(), disabled: append([]setting(nil), m.disabled...), line: true}
}

func (m *mutestingT) apply(s setting) {
	r, p := m.rec, m.p
	switch s.key {
	case "disable":
		m.disabled = append(m.disabled, s)
	case "blacklist":
		r.gap(s, "MD5 checksums of the peer's mutations cannot map to our mutant keys")
	case "exec":
		r.gap(s, "no custom per-mutant exec command")
	case "no-exec":
		gapIfTrue(r, s, "no mode that only generates mutations")
	case "exec-timeout":
		m.execTimeout(s)
	case "do-not-remove-tmp-folder":
		if s.truth() {
			p.keep = true
			r.exact(s, "-keep")
		}
	case "match":
		r.gap(s, "no filter of mutated functions by name")
	case "test-recursive":
		m.recursive(s)
	case "debug", "verbose":
		gapIfTrue(r, s, "no verbose or debug log mode")
	case "html-output", "config:html_output":
		gapIfTrue(r, s, "no HTML report")
	case "config":
		return
	case "arg":
		m.target(s)
	default:
		m.configKey(s)
	}
}

func (m *mutestingT) configKey(s setting) {
	r, p := m.rec, m.p
	switch s.key {
	case "config:skip_without_test":
		r.add(s.label(), "-", Exact, "functions without covering tests are never mutated here", s.source)
	case "config:skip_with_build_tags":
		gapIfTrue(r, s, "no skip of test files that carry build constraints")
	case "config:json_output":
		if s.truth() {
			p.format, p.out = "json", "report.json"
			r.approx(s, "-format json -o report.json", "the report schema is ours, not the peer's")
		}
	case "config:silent_mode":
		gapIfTrue(r, s, "no flag suppresses the statistics output")
	case "config:exclude_dirs":
		m.excludeDirs(s)
	default:
		r.gap(s, "unknown go-mutesting setting, not translated")
	}
}

func (m *mutestingT) execTimeout(s setting) {
	n, err := strconv.Atoi(strings.TrimSpace(s.first()))
	if err != nil || n <= 0 {
		m.rec.gap(s, "not a positive number of seconds")
		return
	}
	m.p.minTimeout = strconv.Itoa(n) + "s"
	m.rec.approx(s, "-min-timeout "+m.p.minTimeout, "the peer's value is the whole timeout; ours is the lower bound of an adaptive timeout")
}

func (m *mutestingT) recursive(s setting) {
	if !s.truth() {
		return
	}
	m.p.scope = "module"
	m.rec.approx(s, "-scope module", "the peer runs go test with /...; ours runs every selected package of the module")
}

func (m *mutestingT) target(s setting) {
	pat := strings.TrimSpace(s.first())
	if strings.HasSuffix(pat, ".go") {
		m.rec.gap(s, "single source files are not targets; ours takes package patterns")
		return
	}
	m.p.patterns = append(m.p.patterns, pat)
	m.rec.exact(s, pat)
}

func (m *mutestingT) excludeDirs(s setting) {
	if len(s.values) == 0 {
		m.rec.add(s.label(), "-", Exact, "unset", s.source)
		return
	}
	for _, dir := range s.values {
		one := setting{key: s.key, values: []string{dir}, source: s.source}
		glob := prefixGlob(dir)
		m.p.addIgnore(glob, "migrated from go-mutesting exclude_dirs")
		m.rec.approx(one, "ignore path "+glob, "the peer matches a path prefix; a waiver silences the mutants after they are generated")
	}
}

func (m *mutestingT) finish(base, hasLines bool) {
	m.p.operators = map[string]bool{}
	disabled := func(name string) (bool, string) {
		for _, d := range m.disabled {
			pat := d.first()
			if pat == name || (strings.HasSuffix(pat, "*") && strings.HasPrefix(name, strings.TrimSuffix(pat, "*"))) {
				return true, d.source
			}
		}
		return false, "default"
	}
	for _, mu := range mutesters {
		off, src := disabled(mu.name)
		if !off {
			for _, c := range mu.classes {
				m.p.addOperator(c)
			}
		}
		if m.line || !hasLines {
			m.operatorRow(mu, off, src)
		}
	}
	for _, d := range m.disabled {
		if !matchesAny(d.first()) {
			m.rec.add("disable "+d.first(), "-", Approximate, "matches no mutator known here", d.source)
		}
	}
}

func matchesAny(pat string) bool {
	for _, mu := range mutesters {
		if pat == mu.name || (strings.HasSuffix(pat, "*") && strings.HasPrefix(mu.name, strings.TrimSuffix(pat, "*"))) {
			return true
		}
	}
	return false
}

func (m *mutestingT) operatorRow(mu mutator, off bool, src string) {
	label := "mutator " + mu.name
	switch {
	case off:
		m.rec.add(label+" (disabled)", "-", Exact, "disabled: nothing to map", src)
	case len(mu.classes) == 0:
		m.rec.add(label, "-", Unsupported, mu.reason, src)
	case mu.approx != "":
		m.rec.add(label, "-operators "+strings.Join(mu.classes, ","), Approximate, mu.approx, src)
	default:
		m.rec.add(label, "-operators "+strings.Join(mu.classes, ","), Exact, "", src)
	}
}

func prefixGlob(dir string) string {
	d := strings.TrimPrefix(dir, "./")
	if strings.HasSuffix(d, "/") {
		return d + "**"
	}
	return d + "*/**"
}
