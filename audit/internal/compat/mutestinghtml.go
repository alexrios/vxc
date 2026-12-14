package compat

import (
	"fmt"
	"html"
	"math"
	"sort"
	"strconv"
	"strings"
)

const mutestingHTMLStyle = `:root { --green: #02d15c; --blue: #0099f7; --red: #ff4053; --violet: #965eeb; --gray50: #f9fafb; --gray100: #f3f4f6; --gray200: #e5e7eb; --gray600: #4b5563; --gray800: #1f2937; --yellow: #f59e0b; --radius: 8px; --shadow: 0 4px 12px rgba(0,0,0,0.08); }
* { margin: 0; padding: 0; box-sizing: border-box; }
body { font-family: 'Segoe UI', system-ui, -apple-system, sans-serif; background: linear-gradient(135deg, var(--gray100), var(--gray50)); background-attachment: fixed; color: var(--gray800); line-height: 1.6; padding: 20px; }
.container { max-width: 1200px; margin: 0 auto; }
.header { text-align: center; margin-bottom: 30px; padding: 30px; background: white; border-radius: var(--radius); box-shadow: var(--shadow); border-left: 4px solid var(--violet); }
.header h1 { font-size: 2.2rem; margin-bottom: 10px; color: var(--violet); }
.stats-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(200px, 1fr)); gap: 15px; margin-bottom: 30px; }
.stat-card { background: white; padding: 20px; border-radius: var(--radius); box-shadow: var(--shadow); text-align: center; border-top: 3px solid; }
.stat-card.total { border-top-color: var(--blue); }
.stat-card.killed { border-top-color: var(--green); }
.stat-card.escaped { border-top-color: var(--red); }
.stat-card.msi { border-top-color: var(--violet); }
.stat-value { font-size: 2rem; font-weight: bold; margin: 10px 0; }
.stat-label { font-size: 1rem; color: var(--gray600); font-weight: 500; }
.warning-box { background: #fff9e6; border: 1px solid #fde68a; border-radius: var(--radius); padding: 20px; margin-bottom: 25px; box-shadow: var(--shadow); border-left: 4px solid var(--yellow); color: #92400e; }
.warning-box-header { display: flex; align-items: center; gap: 10px; margin-bottom: 10px; font-weight: 600; font-size: 1.1rem; }
.file { background: white; margin-bottom: 15px; border-radius: var(--radius); box-shadow: var(--shadow); overflow: hidden; }
.file-header { padding: 15px 20px; font-size: 1.1rem; font-weight: 600; cursor: pointer; display: flex; justify-content: space-between; align-items: center; border-bottom: 1px solid var(--gray200); }
.file-header-info { display: flex; align-items: center; gap: 10px; }
.file-content { max-height: 0; overflow: hidden; }
.file.expanded .file-content { max-height: 10000px; padding: 15px 20px; }
.mutator { margin-bottom: 15px; border: 1px solid var(--gray200); border-radius: 6px; overflow: hidden; }
.mutator-header { padding: 12px 15px; background: white; font-weight: 500; cursor: pointer; }
.mutator-content { max-height: 0; overflow: hidden; background: var(--gray50); }
.mutator.expanded .mutator-content { max-height: 2000px; padding: 15px; }
.diff h3 { margin: 10px 0; font-size: 0.95rem; font-weight: 600; }
.diff-content { background: white; border-radius: 4px; border: 1px solid var(--gray200); overflow: hidden; }
.diff-line { font-family: 'Monaco', 'Consolas', monospace; font-size: 12px; padding: 3px 10px; white-space: pre; }
.diff-line.removed { background-color: rgba(255,64,83,0.1); color: var(--red); }
.diff-line.added { background-color: rgba(2,209,92,0.1); color: var(--green); }
.diff-line.unchanged { background-color: white; }
.controls { text-align: center; margin-bottom: 20px; }
.control-btn { background: var(--violet); color: white; border: none; padding: 10px 20px; border-radius: 6px; cursor: pointer; font-size: 14px; font-weight: 500; margin: 0 5px; }
.warning-icon { font-size: 1.3rem; }
.warning-box-content { line-height: 1.5; }
.mutant-icon { font-size: 0.9rem; }
.mutator-count { background: var(--gray200); color: var(--gray600); padding: 3px 10px; border-radius: 15px; font-size: 0.85rem; font-weight: 600; }
`

const mutestingHTMLScript = `function toggleFile(el) { el.parentElement.classList.toggle('expanded'); }
function toggleMutator(el) { el.parentElement.classList.toggle('expanded'); }
function expandAll() { document.querySelectorAll('.file').forEach(f => { f.classList.add('expanded'); f.querySelectorAll('.mutator').forEach(m => m.classList.add('expanded')); }); }
function collapseAll() { document.querySelectorAll('.file').forEach(f => { f.classList.remove('expanded'); f.querySelectorAll('.mutator').forEach(m => m.classList.remove('expanded')); }); }
`

// MutestingHTML renders the report of go-mutesting as the page --html-output writes: four stat cards, then the escaped mutants grouped by file with their diffs.
func MutestingHTML(rep mutestingReport) []byte {
	st := rep.Stats
	msi := math.Round(st.Msi*10000) / 100
	grouped := map[string][]mutestingMutant{}
	for _, m := range rep.Escaped {
		grouped[m.Mutator.OriginalFilePath] = append(grouped[m.Mutator.OriginalFilePath], m)
	}
	paths := make([]string, 0, len(grouped))
	for p := range grouped {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	var b strings.Builder
	fmt.Fprintf(&b, "<!DOCTYPE html>\n<html>\n<head>\n    <meta charset=\"UTF-8\">\n    <title>Mutation Testing Report</title>\n    <style>\n%s    </style>\n</head>\n<body>\n    <div class=\"container\">\n", mutestingHTMLStyle)
	b.WriteString("        <div class=\"header\">\n            <h1>🔬 Mutation Testing Report</h1>\n            <p>Detailed analysis of code mutation results</p>\n        </div>\n        <div class=\"stats-grid\">\n")
	for _, c := range []struct {
		class, value, label string
	}{
		{"total", strconv.FormatInt(st.TotalMutantsCount, 10), "Total Mutants"},
		{"killed", strconv.FormatInt(st.KilledCount, 10), "Killed"},
		{"escaped", strconv.FormatInt(st.EscapedCount, 10), "Escaped"},
		{"msi", strconv.FormatFloat(msi, 'f', -1, 64) + "%", "MSI"},
	} {
		fmt.Fprintf(&b, "            <div class=\"stat-card %s\">\n                <div class=\"stat-value\">%s</div>\n                <div class=\"stat-label\">%s</div>\n            </div>\n", c.class, c.value, c.label)
	}
	b.WriteString("        </div>\n        <div class=\"warning-box\">\n            <div class=\"warning-box-header\">\n                <span class=\"warning-icon\">⚠️</span>\n                <span>Important Notice</span>\n            </div>\n            <div class=\"warning-box-content\">\n                This report displays only <strong>escaped mutants</strong> that require attention and fixing.\n                These are the mutations that survived your test suite and indicate potential gaps in test coverage.\n                Killed mutants (successfully detected by tests) are not shown in detail to keep the report focused\n                on areas that need improvement.\n            </div>\n        </div>\n")
	b.WriteString("        <div class=\"controls\">\n            <button class=\"control-btn\" onclick=\"expandAll()\">📂 Expand All Files</button>\n            <button class=\"control-btn\" onclick=\"collapseAll()\">📁 Collapse All Files</button>\n        </div>\n")
	for _, p := range paths {
		ms := grouped[p]
		fmt.Fprintf(&b, "        <div class=\"file\">\n            <div class=\"file-header\" onclick=\"toggleFile(this)\">\n                <div class=\"file-header-info\">\n                    <span>📄 %s</span>\n                    <span class=\"mutator-count\">🧬 %d mutants</span>\n                </div>\n            </div>\n            <div class=\"file-content\">\n", html.EscapeString(p), len(ms))
		for _, m := range ms {
			fmt.Fprintf(&b, "                <div class=\"mutator\">\n                    <div class=\"mutator-header\" onclick=\"toggleMutator(this)\">\n                        <span>⚡ Mutator: %s</span>\n                    </div>\n                    <div class=\"mutator-content\">\n                        <div class=\"diff\">\n                            <h3>🔄 Diff:</h3>\n                            <div class=\"diff-content\">\n", html.EscapeString(m.Mutator.MutatorName))
			for _, line := range strings.Split(m.Diff, "\n") {
				class := "unchanged"
				switch {
				case strings.HasPrefix(line, "-"):
					class = "removed"
				case strings.HasPrefix(line, "+"):
					class = "added"
				}
				fmt.Fprintf(&b, "                                <div class=\"diff-line %s\">%s</div>\n", class, strings.ReplaceAll(html.EscapeString(line), "+", "&#43;"))
			}
			b.WriteString("                            </div>\n                        </div>\n                    </div>\n                </div>\n")
		}
		b.WriteString("            </div>\n        </div>\n")
	}
	fmt.Fprintf(&b, "    </div>\n    <script>\n%s    </script>\n</body>\n</html>\n", mutestingHTMLScript)
	return []byte(b.String())
}
