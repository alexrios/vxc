package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/versatile-sh/vxc/bench/measure"
)

const (
	tablesFile  = "docs/benchmarks/tables.json"
	resultsFile = "docs/benchmarks/results.md"
	dataFile    = "docs/benchmarks/src/data.json"
	legacyUntil = measure.LegacyUntil
	gridFile    = "docs/benchmarks/grid.json"
	remeasureID = "remeasure"
)

var (
	blockRe    = regexp.MustCompile(`(?s)<!-- table:([a-z0-9-]+) -->\n.*?<!-- /table -->`)
	unbackedRe = regexp.MustCompile(`<!-- unbacked: (.+?) -->`)
	verdictRe  = regexp.MustCompile(`<!-- generated: verdicts\.mjs -->`)
	sessionRe  = regexp.MustCompile("[Ss]essions? `([^`]+)`(?:(?:,| and) `([^`]+)`)*")
	tickRe     = regexp.MustCompile("`([^`]+)`")
	recordRe   = regexp.MustCompile("[Rr]ecords? `([0-9a-f]{10})`")
	headingRe  = regexp.MustCompile(`(?m)^#{2,4} (.+)$`)
	measureKey = []string{"warm_s", "cold_s", "median_s", "min_s", "cpu_s", "rss_mb", "ratio", "wall_s", "incumbentWallS", "vxcWallS", "instructions"}
)

// TableSpec is one generated table of results.md: the records it selects, whether a row pairs a record with its baseline, and columns
// [heading, field, format] where a field is a record JSON path, peer.<path> or rel:<tool>:<path>; order_by sorts rows by order.
type TableSpec struct {
	ID      string            `json:"id"`
	Where   map[string]any    `json:"where"`
	Pairs   bool              `json:"pairs"`
	Columns [][]string        `json:"columns"`
	Labels  map[string]string `json:"labels"`
	OrderBy string            `json:"order_by"`
	Order   []string          `json:"order"`
}

type tableFile struct {
	Tables []TableSpec `json:"tables"`
}

type entry struct {
	id, invalid, correctedBy string
	legacy, correction       bool
	fields                   map[string]any
}

func resultsCmd(args []string, out, errOut io.Writer) error {
	fs := flag.NewFlagSet("vxbench results", flag.ContinueOnError)
	fs.SetOutput(errOut)
	root := fs.String("root", ".", "the vxc checkout")
	check := fs.Bool("check", false, "fail when results.md is stale, a table or a number has no record, a cited session or record does not exist, or a record lacks its reproduction fields")
	base := fs.String("base", "origin/main", "git revision whose history.jsonl lines must all still be present (append-only), none to skip")
	if err := fs.Parse(args); err != nil {
		return err
	}
	recs, err := measure.ReadHistory(filepath.Join(*root, historyFile))
	if err != nil {
		return err
	}
	all := decode(recs)
	var tf tableFile
	if err := readJSON(filepath.Join(*root, tablesFile), &tf); err != nil {
		return err
	}
	path := filepath.Join(*root, resultsFile)
	in, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	gen, err := render(string(in), tf, all)
	if err != nil {
		return err
	}
	if !*check {
		if gen != string(in) {
			if err := os.WriteFile(path, []byte(gen), 0o600); err != nil {
				return err
			}
		}
		fmt.Fprintf(out, "%d tables generated from %d records\n", len(blockRe.FindAllString(gen, -1)), len(recs))
		return nil
	}
	var problems []string
	if gen != string(in) {
		problems = append(problems, resultsFile+" is stale: run mise run results")
	}
	problems = append(problems, checkTables(gen)...)
	problems = append(problems, checkRecords(recs)...)
	problems = append(problems, checkRenames(recs)...)
	problems = append(problems, checkGrid(*root)...)
	problems = append(problems, checkRatioCaches(tf, all)...)
	problems = append(problems, checkCitations(*root, all)...)
	problems = append(problems, checkAppendOnly(*root, *base, recs)...)
	if len(problems) > 0 {
		return errors.New(strings.Join(problems, "\n"))
	}
	fmt.Fprintf(out, "results: %d generated tables, %d unbacked (re-measure list), %d records (%d legacy)\n", len(blockRe.FindAllString(gen, -1)), len(unbackedRe.FindAllString(gen, -1)), len(recs), countLegacy(all))
	return nil
}

func readJSON(path string, v any) error {
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

func decode(recs []measure.Record) []entry {
	out := make([]entry, len(recs))
	for i, r := range recs {
		raw, _ := json.Marshal(r.Row)
		m := map[string]any{}
		_ = json.Unmarshal(raw, &m)
		m["id"] = r.ID
		out[i] = entry{id: r.ID, legacy: r.Row.V < measure.Recorded, correction: len(r.Row.Corrects) > 0, fields: m}
	}
	for _, c := range recs {
		for _, target := range c.Row.Corrects {
			for i := range out {
				if out[i].id != target {
					continue
				}
				out[i].correctedBy = c.ID
				if c.Row.Invalid {
					out[i].invalid = c.Row.Note
				}
			}
		}
	}
	return out
}

func countLegacy(all []entry) int {
	n := 0
	for _, r := range all {
		if r.legacy {
			n++
		}
	}
	return n
}

func render(doc string, tf tableFile, all []entry) (string, error) {
	specs := map[string]TableSpec{}
	for _, t := range tf.Tables {
		specs[t.ID] = t
	}
	var failed error
	out := blockRe.ReplaceAllStringFunc(doc, func(block string) string {
		id := blockRe.FindStringSubmatch(block)[1]
		var body string
		var err error
		if id == remeasureID {
			body = remeasure(doc, all)
		} else if spec, ok := specs[id]; ok {
			body, err = table(spec, all)
		} else {
			err = fmt.Errorf("results.md: table %q is not in %s", id, tablesFile)
		}
		if err != nil && failed == nil {
			failed = err
		}
		return "<!-- table:" + id + " -->\n" + body + "<!-- /table -->"
	})
	return out, failed
}

type ranked struct {
	rank  int
	cells []string
}

func table(spec TableSpec, all []entry) (string, error) {
	var rows []ranked
	legacy := 0
	for _, r := range all {
		if r.correction || r.invalid != "" || !matches(r.fields, spec.Where) {
			continue
		}
		var peer *entry
		if spec.Pairs {
			if peer = baselineOf(r, all); peer == nil || peer.invalid != "" {
				continue
			}
		}
		cells := make([]string, 0, len(spec.Columns)+1)
		for _, c := range spec.Columns {
			cells = append(cells, cell(r, peer, all, c, spec.Labels))
		}
		ids := "`" + r.id + "`"
		if peer != nil {
			ids += " / `" + peer.id + "`"
		}
		if r.legacy || (peer != nil && peer.legacy) {
			ids += " legacy"
			legacy++
		}
		if r.correctedBy != "" {
			ids += ", corrected by `" + r.correctedBy + "`"
		}
		rows = append(rows, ranked{rank: orderOf(spec, r), cells: append(cells, ids)})
	}
	if len(rows) == 0 {
		return "", fmt.Errorf("%s: table %q selects no record", tablesFile, spec.ID)
	}
	slices.SortStableFunc(rows, func(a, b ranked) int { return a.rank - b.rank })
	var b strings.Builder
	heads := make([]string, 0, len(spec.Columns)+1)
	for _, c := range spec.Columns {
		heads = append(heads, c[0])
	}
	heads = append(heads, "Record")
	b.WriteString("| " + strings.Join(heads, " | ") + " |\n|" + strings.Repeat("---|", len(heads)) + "\n")
	for _, r := range rows {
		b.WriteString("| " + strings.Join(r.cells, " | ") + " |\n")
	}
	if legacy > 0 {
		b.WriteString("\nGenerated by `vxbench results` from `history.jsonl`. `legacy`: recorded before the reproduction fields (no scenario, raw samples or pins), on the re-measure list.\n")
	} else {
		b.WriteString("\nGenerated by `vxbench results` from `history.jsonl`.\n")
	}
	return b.String(), nil
}

func orderOf(spec TableSpec, r entry) int {
	if spec.OrderBy == "" {
		return 0
	}
	i := slices.Index(spec.Order, fmt.Sprint(lookup(r.fields, spec.OrderBy)))
	if i < 0 {
		return len(spec.Order)
	}
	return i
}

func matches(f, where map[string]any) bool {
	for k, want := range where {
		prefix := strings.HasSuffix(k, "~")
		got := fmt.Sprint(lookup(f, strings.TrimSuffix(k, "~")))
		ok := false
		for _, w := range asList(want) {
			if got == w || (prefix && strings.HasPrefix(got, w)) {
				ok = true
			}
		}
		if !ok {
			return false
		}
	}
	return true
}

func asList(v any) []string {
	if xs, ok := v.([]any); ok {
		out := make([]string, len(xs))
		for i, x := range xs {
			out[i] = fmt.Sprint(x)
		}
		return out
	}
	return []string{fmt.Sprint(v)}
}

func baselineOf(r entry, all []entry) *entry {
	base, ok := r.fields["baseline_tool"].(string)
	if !ok {
		return nil
	}
	var loose *entry
	for i := range all {
		b := all[i].fields
		if all[i].correction || b["tool"] != base || b["session"] != r.fields["session"] || b["corpus"] != r.fields["corpus"] || b["mode"] != r.fields["mode"] || fmt.Sprint(b["rules"]) != fmt.Sprint(r.fields["rules"]) {
			continue
		}
		if b["note"] == r.fields["note"] {
			return &all[i]
		}
		if loose == nil {
			loose = &all[i]
		}
	}
	return loose
}

func relative(r entry, all []entry, spec string) any {
	_, path, _ := strings.Cut(spec, ":")
	mine, ok := lookup(r.fields, path).(float64)
	if !ok {
		return nil
	}
	if ref := relativeOf(r, all, spec); ref != nil {
		return mine / lookup(ref.fields, path).(float64)
	}
	return nil
}

func relativeOf(r entry, all []entry, spec string) *entry {
	tool, path, _ := strings.Cut(spec, ":")
	for i := range all {
		f := all[i].fields
		if f["tool"] == tool && f["session"] == r.fields["session"] && f["corpus"] == r.fields["corpus"] && f["mode"] == r.fields["mode"] && f["note"] == r.fields["note"] {
			if ref, ok := lookup(f, path).(float64); ok && ref > 0 {
				return &all[i]
			}
		}
	}
	return nil
}

func sameWork(a, b string) bool {
	state := func(c string) (string, string) {
		f := map[string]string{}
		for _, kv := range strings.Fields(c) {
			k, v, _ := strings.Cut(kv, "=")
			f[k] = v
		}
		if f["result"] == "none" {
			f["result"] = "cold"
		}
		return f["result"], f["build"]
	}
	ra, ba := state(a)
	rb, bb := state(b)
	return ra == rb && (ba == "" || bb == "" || ba == bb)
}

func checkRatioCaches(tf tableFile, all []entry) []string {
	var out []string
	unequal := func(a, b *entry, what string) {
		ca, _ := a.fields["cache"].(string)
		cb, _ := b.fields["cache"].(string)
		if b.invalid != "" || (ca == "" && cb == "") || (ca != "" && cb != "" && sameWork(ca, cb)) {
			return
		}
		out = append(out, fmt.Sprintf("record %s (%v, %v) is published as %s against record %s (%v), but its cache is %q and the other side's is %q: measure both sides in the same cache state (scenarios with equal cache), or append a correction marking the unequal record invalid", a.id, a.fields["tool"], a.fields["corpus"], what, b.id, b.fields["tool"], ca, cb))
	}
	for i := range all {
		r := &all[i]
		if r.correction || r.invalid != "" || r.fields["baseline_tool"] == nil {
			continue
		}
		if peer := baselineOf(*r, all); peer != nil {
			unequal(r, peer, "a ratio")
		}
	}
	for _, spec := range tf.Tables {
		for _, c := range spec.Columns {
			rel, ok := strings.CutPrefix(c[1], "rel:")
			if !ok {
				continue
			}
			for i := range all {
				r := &all[i]
				if r.correction || r.invalid != "" || !matches(r.fields, spec.Where) {
					continue
				}
				if ref := relativeOf(*r, all, rel); ref != nil {
					unequal(r, ref, "column "+c[0]+" of table "+spec.ID)
				}
			}
		}
	}
	return out
}

func lookup(f map[string]any, path string) any {
	var cur any = f
	for _, part := range strings.Split(path, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur = m[part]
	}
	return cur
}

func cell(r entry, peer *entry, all []entry, c []string, labels map[string]string) string {
	src, field := r, c[1]
	if rest, ok := strings.CutPrefix(field, "peer."); ok && peer != nil {
		src, field = *peer, rest
	}
	v := lookup(src.fields, field)
	if rest, ok := strings.CutPrefix(field, "rel:"); ok {
		v = relative(r, all, rest)
	}
	format := ""
	if len(c) > 2 {
		format = c[2]
	}
	text := formatValue(v, format)
	if label := labels[text]; label != "" {
		text = label
	}
	return strings.ReplaceAll(text, "|", "\\|")
}

func formatValue(v any, format string) string {
	switch x := v.(type) {
	case nil:
		return ""
	case []any:
		if rest, ok := strings.CutPrefix(format, "ci:"); ok && len(x) == 2 {
			return "[" + formatValue(x[0], rest) + ", " + formatValue(x[1], rest) + "]"
		}
		if rest, ok := strings.CutPrefix(format, "range:"); ok && len(x) > 0 {
			nums := make([]float64, 0, len(x))
			for _, e := range x {
				if f, ok := e.(float64); ok {
					nums = append(nums, f)
				}
			}
			if len(nums) == 0 {
				return ""
			}
			lo, hi := slices.Min(nums), slices.Max(nums)
			if formatValue(lo, rest) == formatValue(hi, rest) {
				return formatValue(lo, rest)
			}
			return formatValue(lo, rest) + "-" + formatValue(hi, rest)
		}
		parts := make([]string, len(x))
		for i, e := range x {
			parts[i] = formatValue(e, format)
		}
		return strings.Join(parts, ", ")
	case float64:
		switch {
		case format == "p" && x < 0.001:
			return "< 0.001"
		case format == "p":
			return strconv.FormatFloat(x, 'f', 3, 64)
		case format == "int":
			return thousands(int64(x + 0.5))
		case strings.HasPrefix(format, "%"):
			return fmt.Sprintf(format, x)
		}
		return strconv.FormatFloat(x, 'f', -1, 64)
	case string:
		if strings.HasPrefix(format, "%") {
			return fmt.Sprintf(format, x)
		}
	}
	return fmt.Sprint(v)
}

func thousands(n int64) string {
	s := strconv.FormatInt(n, 10)
	for i := len(s) - 3; i > 0 && s[i-1] != '-'; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

func remeasure(doc string, all []entry) string {
	var b strings.Builder
	b.WriteString("| Section | What has no record |\n|---|---|\n")
	for _, at := range unbackedRe.FindAllStringSubmatchIndex(doc, -1) {
		b.WriteString("| " + headingBefore(doc, at[0]) + " | " + strings.ReplaceAll(doc[at[2]:at[3]], "|", "\\|") + " |\n")
	}
	sessions, counts := []string{}, map[string]int{}
	for _, r := range all {
		s := fmt.Sprint(r.fields["session"])
		if !r.legacy {
			continue
		}
		if counts[s] == 0 {
			sessions = append(sessions, s)
		}
		counts[s]++
	}
	b.WriteString("\n| Session | Legacy records (no scenario, raw samples or pins) |\n|---|---|\n")
	for _, s := range sessions {
		fmt.Fprintf(&b, "| `%s` | %d |\n", s, counts[s])
	}
	b.WriteString("\n| Invalid record | Session | Tool | Corpus | Mode | Why |\n|---|---|---|---|---|---|\n")
	for _, r := range all {
		if r.invalid != "" {
			fmt.Fprintf(&b, "| `%s` | `%v` | %v | %v | %v | %s |\n", r.id, r.fields["session"], r.fields["tool"], r.fields["corpus"], r.fields["mode"], strings.ReplaceAll(r.invalid, "|", "\\|"))
		}
	}
	b.WriteString("\nGenerated by `vxbench results`: every table marked unbacked in this file, every legacy record and every record a correction marks invalid (left out of every table). Each is measured again with `mise run bench -- <scenario-id>` before it is cited as a result.\n")
	return b.String()
}

func headingBefore(doc string, at int) string {
	hs := headingRe.FindAllStringSubmatchIndex(doc[:at], -1)
	if len(hs) == 0 {
		return ""
	}
	last := hs[len(hs)-1]
	return doc[last[2]:last[3]]
}

func checkTables(doc string) []string {
	stripped := blockRe.ReplaceAllString(doc, "")
	lines := strings.Split(stripped, "\n")
	var out []string
	inTable, at := false, 0
	for i, line := range lines {
		isRow := strings.HasPrefix(line, "|")
		if isRow && !inTable && !marked(lines, i) {
			out = append(out, fmt.Sprintf("%s: table under %q has no record: generate it from tables.json or mark it <!-- unbacked: reason -->", resultsFile, headingBefore(stripped, at)))
		}
		inTable = isRow
		at += len(line) + 1
	}
	return out
}

func marked(lines []string, i int) bool {
	for j := i - 1; j >= 0 && j >= i-3; j-- {
		if unbackedRe.MatchString(lines[j]) || verdictRe.MatchString(lines[j]) {
			return true
		}
		if strings.TrimSpace(lines[j]) != "" {
			return false
		}
	}
	return false
}

func checkRecords(recs []measure.Record) []string {
	var out []string
	for _, r := range recs {
		row := r.Row
		if err := row.Validate(); err != nil && row.Source != "backfill" {
			out = append(out, fmt.Sprintf("record %s (%s): %v", r.ID, row.Session, err))
		}
		if row.V < measure.Recorded && row.Date > legacyUntil && row.Source != "import" && row.Source != "correction" {
			out = append(out, fmt.Sprintf("record %s (%s, %s): recorded after %s without the reproduction fields; measure it with mise run bench -- <scenario-id>", r.ID, row.Session, row.Date, legacyUntil))
		}
		if row.V < measure.Core && row.Date > measure.CoreFrom && row.Source != "import" && row.Source != "correction" {
			out = append(out, fmt.Sprintf("record %s (%s, %s) is format %d, not the measure/1 core (%d): measure it with mise run bench -- <scenario-id>", r.ID, row.Session, row.Date, row.V, measure.Core))
		}
	}
	return out
}

func checkRenames(recs []measure.Record) []string {
	corrected := map[string]bool{}
	for _, r := range recs {
		for _, id := range r.Row.Corrects {
			corrected[id] = true
		}
	}
	var out []string
	for _, r := range recs {
		if r.Row.UsesPreRenameNames() && !corrected[r.ID] {
			out = append(out, fmt.Sprintf("record %s (%s) carries a pre-rename gvlint or gvbench name and no correction row names it; append a correction", r.ID, r.Row.Session))
		}
	}
	return out
}

func checkGrid(root string) []string {
	raw, err := os.ReadFile(filepath.Join(root, gridFile))
	if err != nil {
		return nil
	}
	var g struct {
		Rows []json.RawMessage `json:"rows"`
	}
	if err := json.Unmarshal(raw, &g); err != nil {
		return []string{gridFile + ": " + err.Error()}
	}
	if len(g.Rows) == 0 {
		return []string{gridFile + " has no rows: fill it from measured records or delete the file"}
	}
	return nil
}

func checkCitations(root string, all []entry) []string {
	sessions, ids := map[string]bool{}, map[string]string{}
	for _, r := range all {
		sessions[fmt.Sprint(r.fields["session"])], ids[r.id] = true, r.invalid
	}
	var out []string
	for _, f := range []string{resultsFile, "docs/benchmarks/methodology.md", "docs/benchmarks/README.md"} {
		raw, err := os.ReadFile(filepath.Join(root, f))
		if err != nil {
			return append(out, err.Error())
		}
		for _, m := range sessionRe.FindAllString(string(raw), -1) {
			for _, s := range tickRe.FindAllStringSubmatch(m, -1) {
				if !sessions[s[1]] {
					out = append(out, fmt.Sprintf("%s cites session %q, which history.jsonl does not hold", f, s[1]))
				}
			}
		}
		for _, m := range recordRe.FindAllStringSubmatch(string(raw), -1) {
			why, ok := ids[m[1]]
			switch {
			case !ok:
				out = append(out, fmt.Sprintf("%s cites record %s, which history.jsonl does not hold", f, m[1]))
			case why != "":
				out = append(out, fmt.Sprintf("%s cites record %s, which a correction marks invalid: %s", f, m[1], why))
			}
		}
	}
	var data any
	if err := readJSON(filepath.Join(root, dataFile), &data); err != nil {
		return append(out, err.Error())
	}
	walkData(data, "", false, sessions, &out)
	return out
}

func walkData(v any, path string, backed bool, sessions map[string]bool, out *[]string) {
	switch x := v.(type) {
	case map[string]any:
		if s, ok := x["session"].(string); ok {
			if !sessions[s] {
				*out = append(*out, fmt.Sprintf("%s %s cites session %q, which history.jsonl does not hold", dataFile, path, s))
			}
			backed = true
		}
		for _, k := range []string{"unbacked", "invalid"} {
			if _, ok := x[k].(string); ok {
				backed = true
			}
		}
		if !backed && slices.ContainsFunc(measureKey, func(k string) bool { _, ok := x[k].(float64); return ok }) {
			*out = append(*out, fmt.Sprintf("%s %s holds measured numbers without a session or an unbacked reason", dataFile, path))
		}
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		for _, k := range keys {
			if path == "" && (k == "verdicts" || k == "verdictBacklog") {
				continue
			}
			walkData(x[k], path+"."+k, backed, sessions, out)
		}
	case []any:
		for i, e := range x {
			walkData(e, fmt.Sprintf("%s[%d]", path, i), backed, sessions, out)
		}
	}
}

func checkAppendOnly(root, base string, recs []measure.Record) []string {
	if base == "none" {
		return nil
	}
	cmd := exec.CommandContext(context.Background(), "git", "show", base+":"+historyFile)
	cmd.Dir = root
	old, err := cmd.Output()
	if err != nil {
		return nil
	}
	have := map[string]bool{}
	for _, r := range recs {
		have[r.ID] = true
	}
	var out []string
	for _, line := range bytes.Split(old, []byte("\n")) {
		if len(bytes.TrimSpace(line)) > 0 && !have[measure.RecordID(line)] {
			out = append(out, fmt.Sprintf("history.jsonl: record %s of %s was edited or removed; records are immutable, append a correcting record instead", measure.RecordID(line), base))
		}
	}
	return out
}
