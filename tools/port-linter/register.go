package main

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

const noticeWidth = 120

var copyrightLine = regexp.MustCompile(`(?m)^\s*(Copyright.*?)\s*$`)

func (p *port) register() error {
	name := p.native("native.go")
	raw, err := os.ReadFile(name)
	if err != nil {
		return err
	}
	src, err := sortedLine(string(raw), "\t\""+vxcNative, "\t\""+vxcNative+p.name+"\"\n")
	if err != nil {
		return err
	}
	if p.host.kind == "named" {
		start := strings.Index(src, "var Checks = ")
		if start < 0 {
			return fmt.Errorf("native.go has no Checks")
		}
		rest, err := sortedLine(src[start:], "\t", "\t"+p.upstream.pkg+"."+p.analyzerVar()+",\n")
		if err != nil {
			return err
		}
		src = src[:start] + rest
	} else {
		entry := fmt.Sprintf("\t{Analyzer: %s.%s, Configure: %s.Configure},\n", p.upstream.pkg, p.analyzerVar(), p.upstream.pkg)
		if src, err = insertBefore(src, "var Linters = []Linter{\n", "\n}\n", entry); err != nil {
			return err
		}
	}
	return os.WriteFile(name, []byte(src), 0o644)
}

func sortedLine(src, prefix, line string) (string, error) {
	lines := strings.SplitAfter(src, "\n")
	last := -1
	for i, l := range lines {
		switch {
		case !strings.HasPrefix(l, prefix) && last >= 0 && strings.TrimSpace(l) != "":
			return strings.Join(lines[:last+1], "") + line + strings.Join(lines[last+1:], ""), nil
		case !strings.HasPrefix(l, prefix):
		case l > line:
			return strings.Join(lines[:i], "") + line + strings.Join(lines[i:], ""), nil
		default:
			last = i
		}
	}
	return "", fmt.Errorf("no line starting with %q to sort %q into", prefix, strings.TrimSpace(line))
}

func (p *port) inventory() error {
	if err := p.markNative(); err != nil {
		return err
	}
	if err := p.notice(); err != nil {
		return err
	}
	return p.fragment()
}

func (p *port) markNative() error {
	name := p.lint("coverage", "golangci.json")
	raw, err := os.ReadFile(name)
	if err != nil {
		return err
	}
	src := string(raw)
	i := strings.Index(src, fmt.Sprintf("\"name\": %q,", p.name))
	const hosted = `"status": "hosted"`
	j := -1
	if i >= 0 {
		j = strings.Index(src[i:], hosted)
	}
	if next := strings.Index(src[i+1:], `"name": `); j < 0 || next >= 0 && j > next {
		return fmt.Errorf("lint/coverage/golangci.json: no hosted status under %s", p.name)
	}
	src = src[:i+j] + `"status": "native"` + src[i+j+len(hosted):]
	return os.WriteFile(name, []byte(src), 0o644)
}

func wrapped(text string, width int) string {
	var lines []string
	line := ""
	for _, w := range strings.Fields(text) {
		if line != "" && len(line)+1+len(w) > width {
			lines = append(lines, line)
			line = ""
		}
		if line != "" {
			line += " "
		}
		line += w
	}
	return strings.Join(append(lines, line), "\n") + "\n"
}

func (p *port) notice() error {
	owner := "see the licence text"
	if m := copyrightLine.FindStringSubmatch(p.upstream.license); m != nil {
		owner = strings.TrimSuffix(m[1], ".")
	}
	text := fmt.Sprintf("lint/typed/native/%s/ is the %s linter of %s %s (https://%s), %s, %s, and lint/typed/native/testdata/upstream/%s/ is its testdata/src with the want notes rewritten to the oracle's diag form and the imports of its own test packages moved under example.com. The comments are stripped and the imports point at the copies vxc owns; the reports, messages and positions are unchanged. The licence text is in lint/typed/native/%s/LICENSE.",
		p.name, p.name, p.entry.Module, p.entry.Version, homepage(p.entry.Module), p.entry.License, owner, p.name, p.name)
	name := filepath.Join(p.root, "NOTICE")
	raw, err := os.ReadFile(name)
	if err != nil {
		return err
	}
	out := strings.TrimRight(string(raw), "\n") + "\n" + wrapped(text, noticeWidth)
	return os.WriteFile(name, []byte(out), 0o644)
}

func homepage(module string) string {
	if majorVersion.MatchString(path.Base(module)) {
		return path.Dir(module)
	}
	return module
}

func (p *port) fragment() error {
	dir := filepath.Join(p.root, "changes")
	if _, err := os.Stat(dir); err != nil {
		return nil
	}
	en := fmt.Sprintf("- `%s` runs on vxc's own port (`lint/typed/native/%s`, from %s %s, %s; see NOTICE) instead of the hosted analyzer. The reports, messages and positions are unchanged: the differential oracle compares both on upstream's test data.",
		p.name, p.name, p.entry.Module, p.entry.Version, p.entry.License)
	pt := fmt.Sprintf("- `%s` roda no port próprio do vxc (`lint/typed/native/%s`, de %s %s, %s; veja NOTICE) em vez do analisador hospedado. Os relatórios, mensagens e posições são os mesmos: o oráculo diferencial compara os dois nos dados de teste do upstream.",
		p.name, p.name, p.entry.Module, p.entry.Version, p.entry.License)
	body := "---\nsection: Changed\n---\n\n## en\n\n" + en + "\n\n## pt-br\n\n" + pt + "\n"
	return os.WriteFile(filepath.Join(dir, fmt.Sprintf("%d-native-%s.md", p.issue, p.name)), []byte(body), 0o644)
}
