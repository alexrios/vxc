package compat

import (
	"fmt"
	"html"
	"sort"
	"strings"
)

const gorgonHTMLStyle = `* { margin: 0; padding: 0; box-sizing: border-box; }
body { font-family: monospace; font-size: 12px; }
.container { display: flex; height: 100vh; }
.sidebar { width: 300px; border-right: 1px solid #ccc; overflow-y: auto; background: #f5f5f5; }
.main { flex: 1; display: flex; flex-direction: column; }
.header { padding: 10px; border-bottom: 1px solid #ccc; background: #fff; }
.stats { display: flex; gap: 20px; }
.stat { display: flex; align-items: baseline; gap: 5px; }
.stat-label { color: #666; }
.stat-value { font-weight: bold; }
.score { font-size: 18px; }
.score.good, .file-score.good { color: #2e7d32; }
.score.amber, .file-score.amber { color: #f57c00; }
.score.bad, .file-score.bad { color: #c62828; }
.content { flex: 1; overflow-y: auto; background: #fff; }
.tree { padding: 10px; }
.tree-node { cursor: pointer; padding: 2px 0; user-select: none; }
.tree-node:hover { background: #e0e0e0; }
.tree-node.selected { background: #d0d0d0; font-weight: bold; }
.tree-dir { padding-left: 15px; }
.tree-file { padding-left: 15px; }
.tree-toggle { display: inline-block; width: 12px; }
.file-score { float: right; margin-right: 5px; font-size: 10px; }
.code-view { padding: 10px; }
.code-line { display: flex; border-bottom: 1px solid #f0f0f0; position: relative; }
.mutation-count { width: 30px; text-align: center; color: #666; font-size: 10px; padding: 2px; }
.line-num { width: 50px; text-align: right; padding-right: 10px; color: #999; border-right: 1px solid #ddd; }
.line-content { flex: 1; padding-left: 10px; white-space: pre; }
.line-killed { background: #c8e6c9; }
.line-survived { background: #ffcdd2; }
.line-timeout, .line-error, .line-untested { background: #fff9c4; }
.line-none { background: #fff; }
.mutant-popup { display: none; position: absolute; left: 30px; top: 100%; background: #fff; border: 1px solid #999; box-shadow: 2px 2px 8px rgba(0,0,0,0.2); padding: 8px; font-size: 11px; z-index: 1000; min-width: 300px; }
.mutant-popup.open { display: block; }
.mutation-count { cursor: pointer; }
.code-view { display: none; }
.code-view.shown { display: block; }
.mutant-item { padding: 3px 0 3px 30px; border-bottom: 1px solid #eee; }
.mutant-status { display: inline-block; padding: 1px 4px; border-radius: 2px; font-size: 10px; font-weight: bold; margin-right: 5px; }
.mutant-status.killed { background: #c8e6c9; color: #2e7d32; }
.mutant-status.survived { background: #ffcdd2; color: #c62828; }
.mutant-status.timeout, .mutant-status.error { background: #fff9c4; color: #f57c00; }
.mutant-status.untested { background: #e0e0e0; color: #666; }
`

const gorgonHTMLScript = `function toggleDir(e, el) {
  e.stopPropagation();
  var dir = el.nextElementSibling;
  var open = dir.style.display === 'none';
  dir.style.display = open ? 'block' : 'none';
  el.querySelector('.tree-toggle').textContent = open ? '\u25bc' : '\u25b6';
}
function showFile(id, el) {
  document.querySelectorAll('.code-view').forEach(function (v) { v.classList.toggle('shown', v.id === id); });
  document.querySelectorAll('.tree-node.selected').forEach(function (n) { n.classList.remove('selected'); });
  if (el) { el.classList.add('selected'); }
}
function togglePopup(e, el) {
  e.stopPropagation();
  var pop = el.parentElement.querySelector('.mutant-popup');
  var open = !pop.classList.contains('open');
  document.querySelectorAll('.mutant-popup.open').forEach(function (p) { p.classList.remove('open'); });
  if (open) { pop.classList.add('open'); }
}
document.addEventListener('click', function () {
  document.querySelectorAll('.mutant-popup.open').forEach(function (p) { p.classList.remove('open'); });
});
var first = document.querySelector('.tree-file');
if (first) { first.click(); }
`

func scoreClass(score, threshold float64) string {
	switch {
	case threshold > 0 && score < threshold:
		return "bad"
	case score < 80:
		return "amber"
	}
	return "good"
}

func fileScore(ms []Mutant) float64 {
	var killed, denom int
	for _, m := range ms {
		switch gorgonStatus(m.Status) {
		case "killed":
			killed++
			denom++
		case "survived", "untested", "timeout":
			denom++
		}
	}
	if denom == 0 {
		return 0
	}
	return float64(killed) / float64(denom) * 100
}

var linePriority = map[string]int{"survived": 4, "timeout": 3, "error": 3, "untested": 2, "killed": 1}

type htmlNode struct {
	name     string
	path     string
	children []*htmlNode
}

func (n *htmlNode) child(name, path string) *htmlNode {
	for _, c := range n.children {
		if c.name == name {
			return c
		}
	}
	c := &htmlNode{name: name, path: path}
	n.children = append(n.children, c)
	return c
}

func commonDir(files []string) string {
	if len(files) == 0 {
		return ""
	}
	prefix := strings.Split(files[0], "/")
	prefix = prefix[:len(prefix)-1]
	for _, f := range files[1:] {
		parts := strings.Split(f, "/")
		n := 0
		for n < len(prefix) && n < len(parts)-1 && prefix[n] == parts[n] {
			n++
		}
		prefix = prefix[:n]
	}
	if len(prefix) == 0 {
		return ""
	}
	return strings.Join(prefix, "/") + "/"
}

func (n *htmlNode) render(b *strings.Builder, scores map[string]float64, threshold float64) {
	sort.Slice(n.children, func(i, j int) bool {
		di, dj := len(n.children[i].children) > 0, len(n.children[j].children) > 0
		if di != dj {
			return di
		}
		return n.children[i].name < n.children[j].name
	})
	for _, c := range n.children {
		if len(c.children) > 0 {
			fmt.Fprintf(b, "<div class=\"tree-node\" onclick=\"toggleDir(event, this)\"><span class=\"tree-toggle\">\u25b6</span><span>%s</span></div>\n<div class=\"tree-dir\" style=\"display:none;\">\n", html.EscapeString(c.name))
			c.render(b, scores, threshold)
			b.WriteString("</div>\n")
			continue
		}
		sc := scores[c.path]
		fmt.Fprintf(b, "<div class=\"tree-node tree-file\" onclick=\"showFile('%s', this)\"><span class=\"tree-toggle\"></span><span>%s</span><span class=\"file-score %s\">%.0f%%</span></div>\n", html.EscapeString(c.path), html.EscapeString(c.name), scoreClass(sc, threshold), sc)
	}
}

// GorgonHTML renders run as the single-page report Gorgon writes to the html output directory: a collapsible file tree with scores, and per file the source with one coloured line per mutated line and a popup of its mutants.
func GorgonHTML(run *Run, threshold float64) []byte {
	stats := run.GorgonStats()
	byFile := map[string][]Mutant{}
	var files []string
	for _, m := range run.Mutants {
		if _, ok := byFile[m.File]; !ok {
			files = append(files, m.File)
		}
		byFile[m.File] = append(byFile[m.File], m)
	}
	sort.Strings(files)
	base := commonDir(files)
	root := &htmlNode{}
	scores := map[string]float64{}
	for _, f := range files {
		scores[f] = fileScore(byFile[f])
		node := root
		parts := strings.Split(strings.TrimPrefix(f, base), "/")
		for k, part := range parts {
			path := ""
			if k == len(parts)-1 {
				path = f
			}
			node = node.child(part, path)
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "<!DOCTYPE html>\n<html>\n<head>\n<meta charset=\"UTF-8\">\n<title>Gorgon Mutation Report</title>\n<style>\n%s</style>\n</head>\n<body>\n<div class=\"container\">\n<div class=\"sidebar\">\n<div class=\"tree\">\n", gorgonHTMLStyle)
	root.render(&b, scores, threshold)
	fmt.Fprintf(&b, "</div>\n</div>\n<div class=\"main\">\n<div class=\"header\">\n<div class=\"stats\">\n<div class=\"stat\"><span class=\"stat-label\">Score:</span><span class=\"stat-value score %s\">%.2f%%</span></div>\n", scoreClass(stats.Score, threshold), stats.Score)
	for _, kv := range []struct {
		l string
		v int
	}{{"Killed", stats.Killed}, {"Survived", stats.Survived}, {"Compile Errors", stats.CompileErrors}, {"Runtime Errors", stats.RuntimeErrors}, {"Timeout", stats.Timeout}, {"Untested", stats.Untested}, {"Invalid", stats.Invalid}, {"Total", stats.Total}} {
		fmt.Fprintf(&b, "<div class=\"stat\"><span class=\"stat-label\">%s:</span><span class=\"stat-value\">%d</span></div>\n", kv.l, kv.v)
	}
	b.WriteString("</div>\n</div>\n<div class=\"content\">\n<div id=\"file-view\">\n")
	for _, f := range files {
		fmt.Fprintf(&b, "<div class=\"code-view\" id=\"%s\">\n<h3>%s</h3>\n", html.EscapeString(f), html.EscapeString(f))
		perLine := map[int][]Mutant{}
		for _, m := range byFile[f] {
			perLine[m.Line] = append(perLine[m.Line], m)
		}
		var src []string
		if run.Source != nil {
			src = lines(run.Source(f))
		}
		for n, text := range src {
			ms := perLine[n+1]
			class, best := "none", 0
			for _, m := range ms {
				st := gorgonStatus(m.Status)
				if p := linePriority[st]; p > best {
					class, best = st, p
				}
			}
			count := ""
			if len(ms) > 0 {
				count = fmt.Sprint(len(ms))
			}
			fmt.Fprintf(&b, "<div class=\"code-line line-%s\"><span class=\"mutation-count\" onclick=\"togglePopup(event, this)\">%s</span><span class=\"line-num\">%d</span><span class=\"line-content\">%s</span>", class, count, n+1, html.EscapeString(text))
			if len(ms) > 0 {
				b.WriteString("<div class=\"mutant-popup\">")
				for _, m := range ms {
					fmt.Fprintf(&b, "<div class=\"mutant-item\"><span class=\"mutant-status %s\">%s</span>%s at %d:%d</div>", gorgonStatus(m.Status), gorgonStatus(m.Status), html.EscapeString(m.Type), m.Line, m.Column)
				}
				b.WriteString("</div>")
			}
			b.WriteString("</div>\n")
		}
		b.WriteString("</div>\n")
	}
	fmt.Fprintf(&b, "</div>\n</div>\n</div>\n</div>\n<script>\n%s</script>\n</body>\n</html>\n", gorgonHTMLScript)
	return []byte(b.String())
}
