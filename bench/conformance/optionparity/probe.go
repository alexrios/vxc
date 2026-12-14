package optionparity

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Table says how to probe the points of one linter: where its fixtures are and which values to try where the schema
// does not settle one (strings, map keys, list items that need sibling keys).
type Table struct {
	// Upstream is the folder of golangci-lint's pkg/golinters holding the linter's testdata; Match keeps the files whose
	// name contains it.
	Upstream, Match string
	// Repo lists folders of this repository whose packages are fixtures too, relative to the repository root.
	Repo []string
	// Keys are the map keys to try for a "*" segment, by the path up to and including it.
	Keys map[string][]string
	// Required are the keys an item or map value always carries, by the path of the item ("x[]") or value ("x.*").
	// The value "$pkg" stands for each fixture package in turn, as a path relative to the module.
	Required map[string]map[string]any
	// With adds keys next to a leaf, in its base and its variant, by the leaf's path.
	With map[string]map[string]any
	// Context is merged into the settings of every probe of the points under a top-level key.
	Context map[string]map[string]any
	// Values are the values to try for a leaf the schema gives no enum for, by its path.
	Values map[string][]any
	// Pairs are the settings to compare for a point no single value shows, by its ID: without the point, then with it.
	Pairs map[string][2]map[string]any
	// Equivalent are the points whose value golangci-lint treats as its default, by ID, with where the source says so:
	// they are recorded as default, never as live.
	Equivalent map[string]string
	// Enable lists linters to enable next to this one for the points under a path prefix, by the prefix: golangci-lint
	// runs the go/analysis linters it enables together, at the strongest load mode any of them asks for.
	Enable map[string][]string
	// Generated sets linters.exclusions.generated for the points under a path prefix, by the prefix.
	Generated map[string]string
	// Output selects a peer output format by point ID for findings whose details text output omits.
	Output map[string]string
	// Cases are recordings of settings no point of the schema reaches, by name: a value of another YAML type, a null
	// item, a value the default hides, an import only the peer's own tables tell apart, a setting the peer drops.
	Cases map[string]Case
}

// Case is one recording outside the inventory: its settings and config, the package it runs on (from the linter's
// fixtures or testdata/cases/<linter>.txtar) with those it imports; a Native one replays with -delegate=false.
type Case struct {
	Unit     string
	Needs    []string
	Settings map[string]any
	Extra    Extra
	Native   bool
}

// Extra is what the configuration holds besides the linter and its settings: the linters enabled next to it and the
// linters.exclusions.generated mode and the output format (text by default).
type Extra struct {
	Also      []string
	Generated string
	Output    string
}

func under(path, prefix string) bool {
	return path == prefix || strings.HasPrefix(path, prefix+".") || strings.HasPrefix(path, prefix+"[]")
}

func (t Table) extra(p Point) Extra {
	path := p.Path
	e := Extra{Output: t.Output[p.ID]}
	for prefix, names := range t.Enable {
		if under(path, prefix) {
			e.Also = append(e.Also, names...)
		}
	}
	slices.Sort(e.Also)
	e.Also = slices.Compact(e.Also)
	for prefix, mode := range t.Generated {
		if under(path, prefix) {
			e.Generated = mode
		}
	}
	return e
}

// Probe is one way to change a point: the settings without it and with it; the point is live when golangci-lint's
// output differs between the two.
type Probe struct {
	Base, Variant map[string]any
}

// Probes lists the probes of p in the order the recorder tries them; pkgs are the fixture packages "$pkg" expands to.
func (t Table) Probes(p Point, pkgs []string) []Probe {
	if pair, ok := t.Pairs[p.ID]; ok {
		return []Probe{{Base: pair[0], Variant: pair[1]}}
	}
	values := t.leafValues(p)
	var out []Probe
	if p.Path == "" {
		for _, v := range values {
			if m, ok := v.(map[string]any); ok {
				out = append(out, Probe{Base: map[string]any{}, Variant: maps.Clone(m)})
			}
		}
		return out
	}
	segs := strings.Split(p.Path, ".")
	for _, v := range values {
		for _, keys := range t.keyChoices(segs) {
			for _, pkg := range orOne(pkgs) {
				base, variant := t.build(segs, keys, v, pkg)
				ctx := t.Context[strings.TrimSuffix(segs[0], "[]")]
				if equal(base, variant) {
					base = map[string]any{}
				}
				out = append(out, Probe{Base: merge(ctx, base), Variant: merge(ctx, variant)})
				if !t.usesPkg(segs) {
					break
				}
			}
		}
	}
	return out
}

func orOne(s []string) []string {
	if len(s) == 0 {
		return []string{""}
	}
	return s
}

func (t Table) usesPkg(segs []string) bool {
	for i := range segs {
		prefix := strings.Join(segs[:i+1], ".")
		for _, v := range t.Required[prefix] {
			if v == "$pkg" {
				return true
			}
		}
	}
	for _, v := range t.Values[strings.Join(segs, ".")] {
		if v == "$pkg" {
			return true
		}
	}
	return false
}

func (t Table) leafValues(p Point) []any {
	switch {
	case p.Value != nil:
		return []any{*p.Value}
	case p.Type == "boolean" && t.Values[p.Path] == nil:
		var def bool
		_ = json.Unmarshal(p.Default, &def)
		return []any{!def}
	}
	return t.Values[strings.TrimSuffix(p.Path, "[]")+suffix(p.Path)]
}

func suffix(path string) string {
	if strings.HasSuffix(path, "[]") {
		return "[]"
	}
	return ""
}

func (t Table) keyChoices(segs []string) [][]string {
	out := [][]string{nil}
	for i, s := range segs {
		if s != "*" {
			continue
		}
		cands := t.Keys[strings.Join(segs[:i+1], ".")]
		if len(cands) == 0 {
			cands = []string{"x"}
		}
		var next [][]string
		for _, prev := range out {
			for _, c := range cands {
				next = append(next, append(append([]string(nil), prev...), c))
			}
		}
		out = next
	}
	return out
}

func (t Table) build(segs, keys []string, leaf any, pkg string) (base, variant map[string]any) {
	path := strings.Join(segs, ".")
	var baseLeaf any
	hasBaseLeaf := false
	if len(segs) > 1 {
		parent := containerPath(segs)
		if r, ok := t.Required[parent][strings.TrimSuffix(segs[len(segs)-1], "[]")]; ok {
			baseLeaf, hasBaseLeaf = r, true
		}
	}
	variant = t.nest(segs, keys, leaf, true, pkg, path)
	base = t.nest(segs, keys, baseLeaf, hasBaseLeaf, pkg, path)
	prune(base)
	return base, variant
}

func prune(m map[string]any) bool {
	for k, v := range m {
		switch v := v.(type) {
		case map[string]any:
			if prune(v) {
				delete(m, k)
			}
		case []any:
			if len(v) == 1 {
				if e, ok := v[0].(map[string]any); ok && prune(e) {
					delete(m, k)
				}
			}
		}
	}
	return len(m) == 0
}

func containerPath(segs []string) string {
	return strings.Join(segs[:len(segs)-1], ".")
}

func (t Table) nest(segs, keys []string, leaf any, withLeaf bool, pkg, leafPath string) map[string]any {
	root := map[string]any{}
	cur := root
	star := 0
	for i, s := range segs {
		prefix := strings.Join(segs[:i+1], ".")
		last := i == len(segs)-1
		if last {
			for k, v := range t.With[leafPath] {
				if _, set := cur[k]; !set {
					cur[k] = v
				}
			}
			if !withLeaf {
				return root
			}
			name := strings.TrimSuffix(s, "[]")
			if s == "*" {
				name = keys[star]
			}
			if strings.HasSuffix(s, "[]") {
				cur[name] = []any{expand(leaf, pkg)}
			} else {
				cur[name] = expand(leaf, pkg)
			}
			return root
		}
		next := map[string]any{}
		for k, v := range t.Required[prefix] {
			next[k] = expand(v, pkg)
		}
		switch {
		case s == "*":
			cur[keys[star]] = next
			star++
		case strings.HasSuffix(s, "[]"):
			cur[strings.TrimSuffix(s, "[]")] = []any{next}
		default:
			cur[s] = next
		}
		cur = next
	}
	return root
}

func expand(v any, pkg string) any {
	if v == "$pkg" {
		return pkg
	}
	return v
}

func merge(ctx, m map[string]any) map[string]any {
	out := maps.Clone(m)
	if out == nil {
		out = map[string]any{}
	}
	for k, v := range ctx {
		if _, set := out[k]; !set {
			out[k] = v
		}
	}
	return out
}

func equal(a, b map[string]any) bool {
	return settingsYAML(a) == settingsYAML(b)
}

func settingsYAML(m map[string]any) string {
	if len(m) == 0 {
		return ""
	}
	b, err := yaml.Marshal(m)
	if err != nil {
		panic(err)
	}
	return string(b)
}

const uncappedIssues = "issues:\n  max-issues-per-linter: 0\n  max-same-issues: 0\n"

// Config is the .golangci.yml that enables the linter and the linters extra, with the settings and no cap on the
// issues printed.
func Config(l Linter, extra Extra, settings map[string]any) string {
	var b strings.Builder
	b.WriteString("version: \"2\"\nlinters:\n  default: none\n")
	enable := extra.Also
	if l.Section == "linters" {
		enable = append([]string{l.Name}, enable...)
	}
	if len(enable) > 0 {
		fmt.Fprintf(&b, "  enable: [%s]\n", strings.Join(enable, ", "))
	}
	if extra.Generated != "" {
		fmt.Fprintf(&b, "  exclusions:\n    generated: %s\n", extra.Generated)
	}
	if l.Section == "linters" {
		writeSettings(&b, l.Name, settings)
	} else {
		fmt.Fprintf(&b, "formatters:\n  enable: [%s]\n", l.Name)
		writeSettings(&b, l.Name, settings)
	}
	if extra.Output != "" {
		fmt.Fprintf(&b, "output:\n  formats:\n    %s:\n      path: stdout\n", extra.Output)
	}
	b.WriteString(uncappedIssues)
	return b.String()
}

func writeSettings(b *strings.Builder, name string, settings map[string]any) {
	y := settingsYAML(settings)
	if y == "" {
		return
	}
	fmt.Fprintf(b, "  settings:\n    %s:\n", name)
	for line := range strings.SplitSeq(strings.TrimRight(y, "\n"), "\n") {
		b.WriteString("      " + line + "\n")
	}
}
