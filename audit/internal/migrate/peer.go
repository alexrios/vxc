package migrate

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/versatile-sh/vxc/audit/internal/yamlmini"
)

type translator interface {
	apply(s setting)
	finish(base, hasLines bool)
	current() *plan
	fork() translator
}

type peer struct {
	name       string
	binaries   []string
	files      func(root, home string) []string
	fromFile   func(src string, data []byte) ([]setting, error)
	fromEnv    func(env []string) []setting
	parseArgs  func(args []string, source string) (sets []setting, run bool)
	configFlag string
	newT       func(r *recorder) translator
}

var peers = []*peer{gremlinsPeer, mutestingPeer, gorgonPeer}

func peerByName(name string) *peer {
	for _, p := range peers {
		if p.name == name {
			return p
		}
	}
	return nil
}

type translated struct {
	base     *plan
	lines    []*plan
	mappings []Mapping
}

func translate(p *peer, base []setting, lines [][]setting) translated {
	rec := &recorder{peer: p.name}
	t := p.newT(rec)
	for _, s := range base {
		t.apply(s)
	}
	t.finish(true, len(lines) > 0)
	out := translated{base: t.current()}
	for _, sets := range lines {
		lt := t.fork()
		if hasArg(sets) {
			lt.current().patterns = nil
		}
		for _, s := range sets {
			lt.apply(s)
		}
		lt.finish(false, true)
		out.lines = append(out.lines, lt.current())
	}
	out.mappings = rec.mappings
	return out
}

func readSettings(p *peer, root, file, label string) ([]setting, error) {
	full := file
	if !filepath.IsAbs(file) {
		full = filepath.Join(root, file)
	}
	data, err := os.ReadFile(full)
	if err != nil {
		return nil, fmt.Errorf("%s: read %s: %w", p.name, label, err)
	}
	sets, err := p.fromFile(label, data)
	if err != nil {
		return nil, fmt.Errorf("%s: %s: %w", p.name, label, err)
	}
	return sets, nil
}

func displayPath(root, home, full string) string {
	if rel := relTo(root, full); rel != full {
		return rel
	}
	if rel, err := filepath.Rel(home, full); home != "" && err == nil && !strings.HasPrefix(rel, "..") {
		return "~/" + filepath.ToSlash(rel)
	}
	return full
}

func existing(paths []string) []string {
	var out []string
	for _, p := range paths {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			out = append(out, p)
		}
	}
	return out
}

func relTo(root, full string) string {
	if rel, err := filepath.Rel(root, full); err == nil && !strings.HasPrefix(rel, "..") {
		return filepath.ToSlash(rel)
	}
	return full
}

func fileSettings(src string, data []byte, prefix string) ([]setting, error) {
	root, err := yamlmini.Parse(data)
	if err != nil {
		return nil, err
	}
	var out []setting
	for _, l := range yamlmini.Flatten(root) {
		values := l.Values
		if prefix == "" && l.Key == "suppress" {
			values = encodeSuppress(suppressEntries(data))
		}
		out = append(out, setting{key: prefix + l.Key, values: values, source: fmt.Sprintf("%s:%d", src, l.Line)})
	}
	return out, nil
}

func isOff(s setting) bool {
	if len(s.values) == 0 {
		return false
	}
	v := strings.TrimSpace(strings.ToLower(s.values[0]))
	return v == "" || v == "false" || v == "0" || v == "0s" || v == "none"
}

func gapIfTrue(r *recorder, s setting, reason string) {
	if s.truth() && !isOff(s) {
		r.gap(s, reason)
		return
	}
	r.add(s.label(), "-", Exact, "off: nothing to map", s.source)
}

func gapIfSet(r *recorder, s setting, reason string) {
	if len(s.values) == 0 || isOff(s) || len(s.values) == 1 && strings.TrimSpace(s.values[0]) == "" {
		r.add(s.label(), "-", Exact, "unset: nothing to map", s.source)
		return
	}
	r.gap(s, reason)
}

func regexToGlob(re string) (string, bool) {
	anchoredStart := strings.HasPrefix(re, "^")
	anchoredEnd := strings.HasSuffix(re, "$")
	body := strings.TrimSuffix(strings.TrimPrefix(re, "^"), "$")
	body = strings.ReplaceAll(body, `\.`, "\x00")
	body = strings.ReplaceAll(body, ".*", "*")
	if body == "" || strings.ContainsAny(body, `\[](){}+?|^$.`) {
		return "", false
	}
	return globFromBody(strings.ReplaceAll(body, "\x00", "."), anchoredStart, anchoredEnd), true
}

func globFromBody(body string, anchoredStart, anchoredEnd bool) string {
	if !strings.Contains(body, "/") {
		g := body
		if !anchoredStart {
			g = "*" + g
		}
		if !anchoredEnd {
			g += "*"
		}
		return g
	}
	g := body
	if !anchoredStart {
		g = "**/" + g
	}
	if !anchoredEnd {
		if strings.HasSuffix(g, "/") {
			g += "**"
		} else {
			g += "/**"
		}
	}
	return g
}

func globIsPattern(p string) string {
	p = strings.TrimPrefix(p, "./")
	switch {
	case strings.HasSuffix(p, "/"):
		return p + "**"
	case !strings.ContainsAny(p, "*?[") && !strings.HasSuffix(p, ".go"):
		return p + "/**"
	}
	return p
}

func hasArg(sets []setting) bool {
	for _, s := range sets {
		if s.key == "arg" {
			return true
		}
	}
	return false
}
