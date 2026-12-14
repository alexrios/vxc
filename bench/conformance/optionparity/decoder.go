package optionparity

import (
	"context"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/tools/txtar"

	"github.com/versatile-sh/vxc/bench/conformance"
)

// Decoder shapes of a list setting: golangci-lint 2.15.0 decodes its config with viper and mapstructure onto the
// defaults, so a null item keeps the default at its position and a string is split at commas.
const (
	NullItem  = "null"
	NullFirst = "null-first"
	Comma     = "comma"
)

type decoderCase struct {
	name    string
	archive *txtar.Archive
}

func (r *Recorder) decoderCases(ctx context.Context, l Linter, t Table, fx fixture, results []outcome) ([]decoderCase, error) {
	var out []decoderCase
	done := map[string]bool{}
	for _, o := range results {
		if o.status != Live || done[o.point.Path] {
			continue
		}
		key, ok := scalarList(o.point.Path)
		if !ok {
			continue
		}
		items, ok := o.variant[key].([]any)
		if !ok || len(items) == 0 || !scalars(items) {
			continue
		}
		done[o.point.Path] = true
		extra := t.extra(o.point)
		for _, shape := range shapes(items, others(l, t, o.point, items[0])) {
			settings := maps.Clone(o.variant)
			settings[key] = shape.value
			got, err := r.observe(ctx, l, extra, settings, fx, o.units)
			if err != nil {
				return nil, err
			}
			if got.Class() == conformance.Errored {
				continue
			}
			omitted, err := r.observe(ctx, l, extra, nil, fx, o.units)
			if err != nil {
				return nil, err
			}
			summary := fmt.Sprintf("%s %s decoded as golangci-lint does: %s", l.Name, o.point.Path, shape.desc)
			a, err := caseArchive(l, extra, summary, settings, nil, fx, o.units, got, omitted)
			if err != nil {
				return nil, err
			}
			out = append(out, decoderCase{name: l.Name + "/" + Slug(o.point.Path) + "~" + shape.name, archive: a})
		}
	}
	return out, nil
}

func (r *Recorder) cases(ctx context.Context, l Linter, t Table, fx fixture) ([]decoderCase, error) {
	if len(t.Cases) == 0 {
		return nil, nil
	}
	fx = fx.with(filepath.Join(r.Dir, "testdata", "cases", l.Name+".txtar"))
	var out []decoderCase
	for _, name := range slices.Sorted(maps.Keys(t.Cases)) {
		c := t.Cases[name]
		var units []string
		for _, u := range append([]string{c.Unit}, c.Needs...) {
			if _, ok := fx.units["x-"+u]; !ok {
				return nil, fmt.Errorf("case %s: no package %s in testdata/extra or testdata/cases of %s", name, u, l.Name)
			}
			units = append(units, "x-"+u)
		}
		got, err := r.observe(ctx, l, c.Extra, c.Settings, fx, units)
		if err != nil {
			return nil, err
		}
		omitted, err := r.observe(ctx, l, c.Extra, nil, fx, units)
		if err != nil {
			return nil, err
		}
		a, err := caseArchive(l, c.Extra, l.Name+" case "+name, c.Settings, nil, fx, units, got, omitted)
		if err != nil {
			return nil, err
		}
		if c.Native {
			a.Comment = append(a.Comment, "args: -delegate=false\n"...)
		}
		out = append(out, decoderCase{name: l.Name + "/case-" + name, archive: a})
	}
	return out, nil
}

func scalarList(path string) (string, bool) {
	key, ok := strings.CutSuffix(path, "[]")
	if !ok || strings.ContainsAny(key, ".*[") {
		return "", false
	}
	return key, true
}

func scalars(items []any) bool {
	for _, v := range items {
		switch v.(type) {
		case string, bool, int, float64:
		default:
			return false
		}
	}
	return true
}

func others(l Linter, t Table, p Point, first any) []any {
	var out []any
	for _, q := range l.Points {
		if q.Path == p.Path && q.Value != nil && *q.Value != fmt.Sprint(first) {
			out = append(out, *q.Value)
		}
	}
	for _, v := range t.Values[p.Path] {
		if fmt.Sprint(v) != fmt.Sprint(first) && v != "$pkg" {
			out = append(out, v)
		}
	}
	return out
}

type shape struct {
	name, desc string
	value      any
}

func shapes(items, others []any) []shape {
	out := []shape{
		{NullItem, "[null]", []any{nil}},
		{NullFirst, fmt.Sprintf("[null, %v]", items[0]), append([]any{nil}, items...)},
	}
	words := make([]string, 0, len(items)+1)
	for _, v := range items {
		words = append(words, fmt.Sprint(v))
	}
	if len(words) == 1 && len(others) > 0 {
		words = append(words, fmt.Sprint(others[0]))
	}
	if len(words) > 1 && !slices.ContainsFunc(words, func(w string) bool { return strings.Contains(w, ",") }) {
		s := strings.Join(words, ",")
		out = append(out, shape{Comma, fmt.Sprintf("%q", s), s})
	}
	return out
}

// Without returns a copy of settings with the key at path removed: from every item of a list and every value of a map
// on the way, so what is left is what vxlint prints when it ignores that one key.
func Without(settings map[string]any, path string) map[string]any {
	out, _ := strip(clone(settings), strings.Split(path, ".")).(map[string]any)
	if out == nil {
		out = map[string]any{}
	}
	return out
}

func clone(v any) any {
	switch v := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, e := range v {
			out[k] = clone(e)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, e := range v {
			out[i] = clone(e)
		}
		return out
	}
	return v
}

func strip(v any, segs []string) any {
	m, ok := v.(map[string]any)
	if !ok || len(segs) == 0 {
		return v
	}
	name, list := strings.CutSuffix(segs[0], "[]")
	keys := []string{name}
	if name == "*" {
		keys = slices.Collect(maps.Keys(m))
	}
	for _, k := range keys {
		if len(segs) == 1 {
			delete(m, k)
			continue
		}
		child, ok := m[k]
		if !ok {
			continue
		}
		if items, isList := child.([]any); list && isList {
			for i := range items {
				items[i] = strip(items[i], segs[1:])
			}
			continue
		}
		m[k] = strip(child, segs[1:])
	}
	return m
}
