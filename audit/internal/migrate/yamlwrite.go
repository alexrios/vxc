package migrate

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/versatile-sh/vxc/audit/internal/policy"
	"github.com/versatile-sh/vxc/audit/internal/yamlmini"
)

var yamlTopOrder = []string{policy.RunKey, "min_score", "max_survived", "max_new_survived", "fail_on", "ignore", "include", "include_sha256"}

var yamlWaiverOrder = []string{"rule", "path", "test", "key", "line", "column", "operator", "reason", "expires"}

var plainScalar = regexp.MustCompile(`^[A-Za-z0-9_./][A-Za-z0-9_./*@+=,() -]*$`)

func nodeValue(n *yamlmini.Node) any {
	switch {
	case n.Null:
		return nil
	case n.IsMap:
		m := map[string]any{}
		for _, k := range n.Keys {
			m[k] = nodeValue(n.M[k])
		}
		return m
	case n.IsList:
		out := make([]any, 0, len(n.List))
		for _, item := range n.List {
			out = append(out, nodeValue(item))
		}
		return out
	}
	switch n.Scalar {
	case "true":
		return true
	case "false":
		return false
	}
	if f, err := strconv.ParseFloat(n.Scalar, 64); err == nil {
		return f
	}
	return n.Scalar
}

func encodeYAML(doc map[string]any) []byte {
	if len(doc) == 0 {
		return []byte("{}\n")
	}
	var b strings.Builder
	writeMap(&b, doc, 0, yamlTopOrder)
	return []byte(b.String())
}

func orderedKeys(m map[string]any, order []string) []string {
	var keys []string
	for _, k := range order {
		if _, ok := m[k]; ok {
			keys = append(keys, k)
		}
	}
	var rest []string
	for k := range m {
		if !slices.Contains(order, k) {
			rest = append(rest, k)
		}
	}
	sort.Strings(rest)
	return append(keys, rest...)
}

func writeMap(b *strings.Builder, m map[string]any, indent int, order []string) {
	pad := strings.Repeat(" ", indent)
	for _, k := range orderedKeys(m, order) {
		writeEntry(b, pad, k+":", m[k], indent)
	}
}

func writeEntry(b *strings.Builder, pad, head string, v any, indent int) {
	switch t := v.(type) {
	case map[string]any:
		if len(t) == 0 {
			fmt.Fprintf(b, "%s%s {}\n", pad, head)
			return
		}
		fmt.Fprintf(b, "%s%s\n", pad, head)
		writeMap(b, t, indent+2, nil)
	case []any:
		writeList(b, pad, head, t, indent)
	case []policy.Waiver:
		items := make([]any, len(t))
		for i, w := range t {
			items[i] = waiverMap(w)
		}
		writeList(b, pad, head, items, indent)
	default:
		fmt.Fprintf(b, "%s%s %s\n", pad, head, scalar(v))
	}
}

func writeList(b *strings.Builder, pad, head string, items []any, indent int) {
	if len(items) == 0 {
		fmt.Fprintf(b, "%s%s []\n", pad, head)
		return
	}
	fmt.Fprintf(b, "%s%s\n", pad, head)
	for _, item := range items {
		m, ok := item.(map[string]any)
		if !ok {
			fmt.Fprintf(b, "%s  - %s\n", pad, scalar(item))
			continue
		}
		var inner strings.Builder
		writeMap(&inner, m, indent+4, yamlWaiverOrder)
		text := inner.String()
		fmt.Fprintf(b, "%s  - %s", pad, strings.TrimPrefix(text, strings.Repeat(" ", indent+4)))
	}
}

func waiverMap(w policy.Waiver) map[string]any {
	m := map[string]any{}
	set := func(k, v string) {
		if v != "" {
			m[k] = v
		}
	}
	set("rule", w.Rule)
	set("path", w.Path)
	set("test", w.Test)
	set("key", w.Key)
	set("operator", w.Operator)
	set("reason", w.Reason)
	set("expires", w.Expires)
	if w.Line > 0 {
		m["line"] = float64(w.Line)
	}
	if w.Column > 0 {
		m["column"] = float64(w.Column)
	}
	return m
}

func scalar(v any) string {
	switch t := v.(type) {
	case nil:
		return "null"
	case bool:
		return strconv.FormatBool(t)
	case float64:
		return strconv.FormatFloat(t, 'g', -1, 64)
	case int:
		return strconv.Itoa(t)
	case string:
		return quoteScalar(t)
	}
	return quoteScalar(fmt.Sprint(v))
}

func quoteScalar(s string) string {
	if _, err := strconv.ParseFloat(s, 64); err == nil || s == "true" || s == "false" || s == "null" || s == "~" {
		return strconv.Quote(s)
	}
	if plainScalar.MatchString(s) && !strings.HasSuffix(s, " ") && !strings.Contains(s, ": ") {
		return s
	}
	return strconv.Quote(s)
}
