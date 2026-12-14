package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/versatile-sh/vxc/audit/internal/engine"
	"github.com/versatile-sh/vxc/audit/internal/policy"
	"github.com/versatile-sh/vxc/audit/internal/yamlmini"
)

const (
	levelQuick    = "quick"
	levelStandard = "standard"
	levelThorough = "thorough"

	quickOperators = "extreme,cond,boundary,arith,logic,incdec"
	quickBudget    = "2m"
)

var levels = []string{levelQuick, levelStandard, levelThorough}

type runKey struct {
	key        string
	flag       string
	mutateOnly bool
}

var runKeys = []runKey{
	{key: "level", flag: "level"},
	{key: "operators", flag: "operators", mutateOnly: true},
	{key: "since", flag: "since"},
	{key: "only", flag: "only"},
	{key: "exclude", flag: "exclude"},
	{key: "arid", flag: "arid"},
	{key: "budget", flag: "budget", mutateOnly: true},
	{key: "jobs", flag: "j"},
	{key: "timeout_factor", flag: "timeout-factor"},
	{key: "min_timeout", flag: "min-timeout"},
	{key: "max_timeout", flag: "max-timeout"},
	{key: "verdict", flag: "verdict"},
	{key: "confirm_survivors", flag: "confirm-survivors"},
	{key: "cache", flag: "cache"},
}

type effectiveRow struct {
	key, value, source string
}

type effectiveConfig struct {
	path string
	run  []effectiveRow
	gate []effectiveRow
}

type stringList []string

func (s *stringList) String() string {
	return strings.Join(*s, ",")
}

func (s *stringList) Set(v string) error {
	*s = append(*s, v)
	return nil
}

var baseRef = findBaseRef

func findBaseRef(dir string) string {
	var candidates []string
	if b := os.Getenv("GITHUB_BASE_REF"); b != "" {
		candidates = append(candidates, "origin/"+b)
	}
	candidates = append(candidates, "origin/main", "origin/master")
	for _, ref := range candidates {
		cmd := exec.Command("git", "rev-parse", "--verify", "--quiet", ref+"^{commit}")
		cmd.Dir = dir
		if cmd.Run() == nil {
			return ref
		}
	}
	return ""
}

func presetFor(level, dir string) map[string][]string {
	switch level {
	case levelQuick:
		p := map[string][]string{"operators": {quickOperators}, "budget": {quickBudget}, "arid": {"true"}}
		if ref := baseRef(dir); ref != "" {
			p["since"] = []string{ref}
		}
		return p
	case levelThorough:
		return map[string][]string{"operators": {engine.All}, "budget": {"0"}, "confirm_survivors": {"true"}}
	}
	return nil
}

type fileRun struct {
	path  string
	nodes map[string]*yamlmini.Node
}

func configFile(o *options, dir string) (string, error) {
	if o.policyPath != "" {
		return o.policyPath, nil
	}
	path, former, err := policy.Resolve(dir)
	if err != nil || former {
		return "", err
	}
	return path, nil
}

func displayPath(dir, path string) string {
	if rel, err := filepath.Rel(dir, path); err == nil && path != "" && !strings.HasPrefix(rel, "..") {
		return rel
	}
	return path
}

func readRunFile(path, shown string) (fileRun, error) {
	fr := fileRun{path: shown, nodes: map[string]*yamlmini.Node{}}
	if !policy.IsYAML(path) {
		return fr, nil
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return fr, nil
	}
	if err != nil {
		return fr, fmt.Errorf("config: read %s: %w", shown, err)
	}
	root, err := yamlmini.Parse(data)
	if err != nil {
		return fr, fmt.Errorf("config: %s: %w", shown, err)
	}
	run := root.M[policy.RunKey]
	if run == nil || run.Null {
		return fr, nil
	}
	if !run.IsMap {
		return fr, fmt.Errorf("config: %s: line %d: run: want a mapping", shown, run.Line)
	}
	for _, k := range run.Keys {
		if !slices.ContainsFunc(runKeys, func(r runKey) bool { return r.key == k }) {
			return fr, fmt.Errorf("config: %s: line %d: unknown run key %q (want %s)", shown, run.M[k].Line, k, strings.Join(runKeyNames(), ", "))
		}
		fr.nodes[k] = run.M[k]
	}
	return fr, nil
}

func runKeyNames() []string {
	names := make([]string, len(runKeys))
	for i, r := range runKeys {
		names[i] = r.key
	}
	return names
}

func nodeValues(n *yamlmini.Node) ([]string, error) {
	switch {
	case n.Null:
		return []string{""}, nil
	case n.IsMap:
		return nil, errors.New("want a scalar or a list")
	case n.IsList:
		return policy.YAMLStrings("", n)
	}
	return []string{n.Scalar}, nil
}

func applyValues(fs *flag.FlagSet, r runKey, values []string) error {
	if len(values) != 1 && r.key != "only" && r.key != "exclude" {
		return errors.New("want one value, not a list")
	}
	for _, v := range values {
		if err := fs.Set(r.flag, v); err != nil {
			return err
		}
	}
	return nil
}

func applyRunConfig(fs *flag.FlagSet, o *options, explicit map[string]string) (*effectiveConfig, error) {
	dir, err := os.Getwd()
	if err != nil {
		return nil, fmt.Errorf("working directory: %w", err)
	}
	path, err := configFile(o, dir)
	if err != nil {
		return nil, err
	}
	shown := displayPath(dir, path)
	eff := &effectiveConfig{path: shown}
	var fr fileRun
	if path != "" {
		if _, err := policy.Load(path); err != nil {
			return nil, err
		}
		if fr, err = readRunFile(path, shown); err != nil {
			return nil, err
		}
	}
	level, err := resolveLevel(fs, o, explicit, fr)
	if err != nil {
		return nil, err
	}
	preset := presetFor(level, dir)
	for _, r := range runKeys {
		if r.key == "level" {
			continue
		}
		source, err := applyKey(fs, o, r, explicit, fr, preset, level)
		if err != nil {
			return nil, err
		}
		value := valueOf(fs, o, r)
		if r.key == "budget" && source == "default" && o.budget == 0 && o.mutate && !o.thorough {
			o.autoBudget = true
			value = fmt.Sprintf("0 (%s once more than %d mutants are planned)", defaultAutoBudget, autoBudgetOver)
		}
		eff.run = append(eff.run, effectiveRow{key: r.key, value: value, source: source})
	}
	eff.run = append([]effectiveRow{{key: "level", value: level, source: levelSource(explicit, fr)}}, eff.run...)
	o.level = level
	if eff.gate, err = gateRows(o, path); err != nil {
		return nil, err
	}
	return eff, nil
}

func levelSource(explicit map[string]string, fr fileRun) string {
	if s, ok := explicit["level"]; ok {
		return s
	}
	if n := fr.nodes["level"]; n != nil {
		return fmt.Sprintf("%s:%d", fr.path, n.Line)
	}
	return "default"
}

func resolveLevel(fs *flag.FlagSet, o *options, explicit map[string]string, fr fileRun) (string, error) {
	level := levelStandard
	if _, ok := explicit["level"]; ok {
		level = o.level
	} else if n := fr.nodes["level"]; n != nil {
		vals, err := nodeValues(n)
		if err != nil || len(vals) != 1 {
			return "", fmt.Errorf("config: %s: line %d: run.level: want one of %s", fr.path, n.Line, strings.Join(levels, ", "))
		}
		level = vals[0]
		if err := fs.Set("level", level); err != nil {
			return "", err
		}
	}
	if !slices.Contains(levels, level) {
		line := ""
		if n := fr.nodes["level"]; n != nil {
			line = fmt.Sprintf("%s: line %d: ", fr.path, n.Line)
		}
		return "", fmt.Errorf("config: %srun.level %q: want %s", line, level, strings.Join(levels, ", "))
	}
	return level, nil
}

func applyKey(fs *flag.FlagSet, o *options, r runKey, explicit map[string]string, fr fileRun, preset map[string][]string, level string) (string, error) {
	if src, ok := explicit[r.flag]; ok {
		return src, nil
	}
	if n := fr.nodes[r.key]; n != nil {
		vals, err := nodeValues(n)
		inactive := r.mutateOnly && !o.mutate
		if err == nil && !inactive {
			err = applyValues(fs, r, vals)
		}
		if err != nil {
			return "", fmt.Errorf("config: %s: line %d: run.%s: %w", fr.path, n.Line, r.key, err)
		}
		return fmt.Sprintf("%s:%d%s", fr.path, n.Line, inactiveNote(inactive)), nil
	}
	if vals, ok := preset[r.key]; ok {
		if r.mutateOnly && !o.mutate {
			return "level " + level + inactiveNote(true), nil
		}
		if err := applyValues(fs, r, vals); err != nil {
			return "", fmt.Errorf("config: level %s: %s: %w", level, r.key, err)
		}
		return "level " + level, nil
	}
	return "default", nil
}

func inactiveNote(inactive bool) string {
	if inactive {
		return " (not applied: needs -mutate)"
	}
	return ""
}

func valueOf(fs *flag.FlagSet, o *options, r runKey) string {
	if r.key == "only" {
		keys := make([]string, 0, len(o.only))
		for k := range o.only {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		return strings.Join(keys, ",")
	}
	if f := fs.Lookup(r.flag); f != nil {
		return f.Value.String()
	}
	return ""
}

func writeEffective(w io.Writer, eff *effectiveConfig) {
	if eff.path == "" {
		fmt.Fprintln(w, "config file: none")
	} else {
		fmt.Fprintf(w, "config file: %s\n", eff.path)
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "run:")
	for _, r := range eff.run {
		fmt.Fprintf(tw, "  %s\t%s\t%s\n", r.key, r.value, r.source)
	}
	fmt.Fprintln(tw, "gate:")
	for _, r := range eff.gate {
		fmt.Fprintf(tw, "  %s\t%s\t%s\n", r.key, r.value, r.source)
	}
	tw.Flush()
}

func gateRows(o *options, path string) ([]effectiveRow, error) {
	if path == "" {
		return nil, nil
	}
	file, err := policy.Load(path)
	if err != nil {
		return nil, err
	}
	lines := map[string]int{}
	if policy.IsYAML(path) {
		if data, err := os.ReadFile(path); err == nil {
			if root, err := yamlmini.Parse(data); err == nil {
				for k, n := range root.M {
					lines[k] = n.Line
				}
			}
		}
	}
	src := func(key string) string {
		if n, ok := lines[key]; ok {
			return fmt.Sprintf("%s:%d", filepath.Base(path), n)
		}
		return filepath.Base(path)
	}
	eff := effectivePolicy(file, *o)
	var rows []effectiveRow
	if eff.MinScore != nil {
		s := src("min_score")
		if file.MinScore == nil || *eff.MinScore != *file.MinScore {
			s = "flag -fail-under"
		}
		rows = append(rows, effectiveRow{"min_score", fmt.Sprintf("%g", *eff.MinScore), s})
	}
	if eff.MaxSurvived != nil {
		s := src("max_survived")
		if file.MaxSurvived == nil || *eff.MaxSurvived != *file.MaxSurvived {
			s = "flag -max-survived"
		}
		rows = append(rows, effectiveRow{"max_survived", fmt.Sprint(*eff.MaxSurvived), s})
	}
	if eff.MaxNewSurvived != nil {
		rows = append(rows, effectiveRow{"max_new_survived", fmt.Sprint(*eff.MaxNewSurvived), src("max_new_survived")})
	}
	if len(eff.FailOn) > 0 {
		rows = append(rows, effectiveRow{"fail_on", strings.Join(eff.FailOn, ","), src("fail_on")})
	}
	if len(eff.Ignore) > 0 {
		rows = append(rows, effectiveRow{"ignore", fmt.Sprintf("%d waivers", len(eff.Ignore)), src("ignore")})
	}
	if eff.Include != "" {
		rows = append(rows, effectiveRow{"include", eff.Include, src("include")})
	}
	return rows, nil
}

func runConfig(args []string, stdout, stderr io.Writer) int {
	return runAnalyze(append([]string{"-print-config"}, args...), stdout, stderr)
}
