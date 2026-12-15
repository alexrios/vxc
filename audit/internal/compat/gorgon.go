package compat

import (
	"bufio"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/versatile-sh/vxc/audit/report"
)

var gorgonOperators = map[string]string{
	"arith": "arithmetic_flip", "cond": "condition_negation", "logic": "logical_operator",
	"boundary": "boundary_value", "invert-assignments": "assignment_operator", "assign-compound": "assignment_operator",
	"extreme": "empty_body", "return-zero": "pointer_returns", "switch-default-removal": "switch_remove_default",
	"case-swap": "swap_case_bodies", "case-body-swap": "swap_case_bodies", "if-negate": "negate_condition", "for-true": "for_condition_true", "loop-condition": "for_condition_false", "error-return-nil": "error_return_nil", "incdec": "inc_dec_flip", "invert-negatives": "sign_toggle", "unary-plus": "sign_toggle",
	"arith-flip": "arithmetic_flip", "binary-math": "binary_math",
	"const-replacement": "constant_replacement", "variable-replacement": "variable_replacement",
	"early-return-removal": "early_return_removal", "loop-body-removal": "loop_body_removal",
	"loop-break-first": "loop_break_first", "invert-loopctrl": "loop_break_removal", "defer-removal": "defer_removal",
	"if-true": "if_condition_true", "if-false": "if_condition_false", "call-removal": "function_call_removal",
	"nil-check-removal": "nil_check_removal", "error-check-removal": "error_check_removal",
	"goroutine-removal": "goroutine_removal", "panic-removal": "panic_removal",
}

// GorgonOperator names the Gorgon operator that matches one of our operator classes.
func GorgonOperator(class string) string {
	if n, ok := gorgonOperators[class]; ok {
		return n
	}
	return class
}

// Gorgon holds the settings of a Gorgon run that shape its output and exit code.
type Gorgon struct {
	Threshold    float64
	ShowKilled   bool
	ShowSurvived bool
	DryRun       bool
	Outputs      []string
	Badge        string
	Exclude      []string
	Include      []string
	Skip         []string
	SkipFunc     []string
	DirRules     []DirRule
	Suppress     []SuppressEntry
	Base         string
	Root         string
}

// ParseGorgon reads the merged Gorgon settings, keyed as in gorgon.yml.
func ParseGorgon(set map[string][]string) (Gorgon, error) {
	var g Gorgon
	first := func(k string) string {
		if v := set[k]; len(v) > 0 {
			return strings.TrimSpace(v[0])
		}
		return ""
	}
	flag := func(k string) bool {
		v, ok := set[k]
		if !ok {
			return false
		}
		if len(v) == 0 {
			return true
		}
		b, err := strconv.ParseBool(strings.TrimSpace(v[0]))
		return err != nil || b
	}
	if t := first("threshold"); t != "" {
		f, err := strconv.ParseFloat(t, 64)
		if err != nil || f < 0 || f > 100 {
			return g, fmt.Errorf("threshold %q: want a percent from 0 to 100", t)
		}
		g.Threshold = f
	}
	g.ShowKilled, g.ShowSurvived, g.DryRun = flag("show_killed"), flag("show_survived"), flag("dry_run")
	g.Outputs = set["outputs"]
	g.Badge = first("badge")
	g.Exclude, g.Include, g.Skip, g.SkipFunc = set["exclude"], set["include"], set["skip"], set["skip_func"]
	g.Base = first("base")
	return g, nil
}

// GorgonStats are the counters of the Gorgon report; Score is killed / (killed + survived + untested + timeout) as a percent.
type GorgonStats struct {
	Killed        int     `json:"killed" xml:"killed,attr"`
	Survived      int     `json:"survived" xml:"survived,attr"`
	Untested      int     `json:"untested" xml:"untested,attr"`
	Timeout       int     `json:"timeout" xml:"timeout,attr"`
	CompileErrors int     `json:"compile_errors" xml:"compile_errors,attr"`
	RuntimeErrors int     `json:"runtime_errors" xml:"runtime_errors,attr"`
	TotalErrors   int     `json:"total_errors" xml:"total_errors,attr"`
	Invalid       int     `json:"invalid" xml:"invalid,attr"`
	Total         int     `json:"total" xml:"total,attr"`
	Score         float64 `json:"score" xml:"score,attr"`
}

func gorgonStatus(s Status) string {
	switch s {
	case Killed:
		return "killed"
	case Lived:
		return "survived"
	case TimedOut:
		return "timeout"
	case NotViable, Errored:
		return "error"
	}
	return "untested"
}

// Stats counts the mutants of run the way Gorgon does; a not-viable mutant is a compile error killed by "(compiler)".
func (r *Run) GorgonStats() GorgonStats {
	var s GorgonStats
	s.Total = len(r.Mutants)
	for _, m := range r.Mutants {
		if m.Status == NotViable {
			s.CompileErrors++
			continue
		}
		switch gorgonStatus(m.Status) {
		case "killed":
			s.Killed++
		case "survived":
			s.Survived++
		case "timeout":
			s.Timeout++
		case "invalid":
			s.Invalid++
		case "error":
			s.RuntimeErrors++
		default:
			s.Untested++
		}
	}
	s.TotalErrors = s.CompileErrors + s.RuntimeErrors
	if d := s.Killed + s.Survived + s.Untested + s.Timeout; d > 0 {
		s.Score = float64(s.Killed) / float64(d) * 100
	}
	return s
}

func (g Gorgon) unfiltered() bool {
	return len(g.Exclude)+len(g.Include)+len(g.Skip)+len(g.SkipFunc)+len(g.DirRules)+len(g.Suppress) == 0
}

func panicCalls(have []Mutant) []Mutant {
	var out []Mutant
	calls := false
	for _, m := range have {
		calls = calls || m.Type == "function_call_removal"
	}
	if !calls {
		return nil
	}
	for _, m := range have {
		if m.Type == "panic_removal" {
			c := m
			c.Type = "function_call_removal"
			out = append(out, c)
		}
	}
	return out
}

func (g Gorgon) prepare(run *Run) {
	profile := NewGorgonProfile(run.Root, run.Source)
	kept := run.Mutants[:0]
	for _, m := range run.Mutants {
		name, ok := profile.Name(m)
		if !ok {
			continue
		}
		m.Type = name
		profile.Relocate(&m)
		if run.Root != "" && !filepath.IsAbs(m.File) {
			m.File = filepath.Join(run.Root, m.File)
		}
		kept = append(kept, m)
	}
	extra := g.unfiltered() && run.DiffRef == ""
	if extra {
		kept = append(kept, panicCalls(kept)...)
	}
	count := len(kept)
	run.Mutants = kept
	if extra {
		run.Mutants = append(run.Mutants, profile.MissingVariableSites(kept)...)
		run.Mutants = append(run.Mutants, profile.MissingUnviableSites(run.Mutants)...)
	}
	for i := count; i < len(run.Mutants); i++ {
		m := &run.Mutants[i]
		if m.Type == "" {
			m.Type = "variable_replacement"
		}
		if run.Root != "" && !filepath.IsAbs(m.File) {
			m.File = filepath.Join(run.Root, m.File)
		}
	}
	sortByPosition(run.Mutants, func(*Mutant) int { return 0 })
	for i := range run.Mutants {
		run.Mutants[i].ID = strconv.Itoa(i + 1)
	}
}

// WriteGorgon prints the Gorgon console report, writes the configured outputs and returns the exit code.
func (g Gorgon) WriteGorgon(stdout, stderr io.Writer, run *Run) int {
	out, errs := buffered(stdout, stderr)
	defer out.Flush()
	return g.report(out, errs, run)
}

func (g Gorgon) report(stdout *bufio.Writer, stderr io.Writer, run *Run) int {
	ApplyDirectives(run, FlavorGorgon)
	g.prepare(run)
	if g.DryRun {
		fmt.Fprintf(stdout, "Total mutants: %d\n\n", len(run.Mutants))
		for _, m := range run.Mutants {
			fmt.Fprintf(stdout, "#%s %s:%d:%d (%s)\n", m.ID, m.File, m.Line, m.Column, m.Type)
		}
		return 0
	}
	stats := run.GorgonStats()
	if err := g.writeText(stdout, run, stats); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	_ = stdout.Flush()
	if err := g.writeOutputs(run, stats); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if g.Threshold > 0 && stats.Killed+stats.Survived+stats.Untested+stats.Timeout > 0 && stats.Score < g.Threshold {
		fmt.Fprintf(stderr, "mutation score %.2f%% is below threshold %.2f%%\n", stats.Score, g.Threshold)
		fmt.Fprintf(stderr, "vxaudit: note: %d killed, %d survived, %d untested, %d timeout; %d compile errors and %d invalid are left out of the score as Gorgon does. Gorgon counts any failing run as a kill; vxaudit counts a kill only when a test fails on the mutant (-recheck %s), so a threshold set against Gorgon's number can sit above ours: measure once with `vxaudit -mutate -update-baseline` and set the threshold from that score (vxaudit migrate suggests it).\n", stats.Killed, stats.Survived, stats.Untested, stats.Timeout, stats.CompileErrors, stats.Invalid, "targeted")
		return 1
	}
	return 0
}

func (g Gorgon) writeText(w io.Writer, run *Run, s GorgonStats) error {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "Mutation Score\tKilled\tSurvived\tCompile Errors\tRuntime Errors\tTimeout\tUntested\tInvalid\tTotal")
	fmt.Fprintf(tw, "%.2f%%\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\n", s.Score, s.Killed, s.Survived, s.CompileErrors, s.RuntimeErrors, s.Timeout, s.Untested, s.Invalid, s.Total)
	if err := tw.Flush(); err != nil {
		return err
	}
	if out, ok := w.(*bufio.Writer); ok {
		if err := out.Flush(); err != nil {
			return err
		}
	}
	if s.Killed > 0 {
		fmt.Fprintf(w, "\n%s", topKillers(run, 10))
	}
	if s.Killed > 0 && g.ShowKilled {
		fmt.Fprintln(w, "\nKilled Mutants:")
		for _, m := range run.Mutants {
			if m.Status != Killed {
				continue
			}
			by := "(unknown)"
			if len(m.KilledBy) > 0 {
				by = m.KilledBy[0]
			}
			fmt.Fprintf(w, "- #%s %s:%d:%d (%s) killed by %s (%s)\n", m.ID, m.File, m.Line, g.textColumn(run, m), m.Type, by, m.Wall.Round(time.Millisecond))
		}
	}
	if g.ShowSurvived {
		fmt.Fprintln(w, "\nSurvived Mutants:")
		none := true
		for _, m := range run.Mutants {
			if m.Status == Lived {
				none = false
				fmt.Fprintf(w, "- survived in %s:%d:%d (Operator: %s)\n", m.File, m.Line, g.textColumn(run, m), m.Type)
			}
		}
		if none {
			fmt.Fprintln(w, "  (none)")
		}
	}
	return nil
}

func topKillers(run *Run, limit int) string {
	kills := map[string]int{}
	for _, m := range run.Mutants {
		if m.Status == Killed && len(m.KilledBy) > 0 {
			kills[m.KilledBy[0]]++
		}
	}
	if len(kills) == 0 {
		return ""
	}
	type pair struct {
		name  string
		count int
	}
	var ps []pair
	for n, c := range kills {
		ps = append(ps, pair{n, c})
	}
	sort.Slice(ps, func(i, j int) bool {
		if ps[i].count != ps[j].count {
			return ps[i].count > ps[j].count
		}
		return ps[i].name < ps[j].name
	})
	var b strings.Builder
	b.WriteString("Top Killing Tests:\n")
	for i := 0; i < min(limit, len(ps)); i++ {
		fmt.Fprintf(&b, "  %-50s %d kills\n", ps[i].name, ps[i].count)
	}
	return b.String()
}

type gorgonJSONMutant struct {
	ID       int    `json:"id"`
	Status   string `json:"status"`
	Operator string `json:"operator"`
	File     string `json:"file"`
	Line     int    `json:"line"`
	Column   int    `json:"column"`
	KilledBy string `json:"killed_by,omitempty"`
	Error    string `json:"error,omitempty"`
}

type gorgonJSON struct {
	Summary GorgonStats        `json:"summary"`
	Mutants []gorgonJSONMutant `json:"mutants"`
}

// GorgonJSON encodes run as the json output of Gorgon, indented by two spaces.
func GorgonJSON(run *Run) ([]byte, error) {
	rep := gorgonJSON{Summary: run.GorgonStats(), Mutants: make([]gorgonJSONMutant, 0, len(run.Mutants))}
	for i, m := range run.Mutants {
		jm := gorgonJSONMutant{ID: i + 1, Status: gorgonStatus(m.Status), Operator: m.Type, File: m.File, Line: m.Line, Column: m.Column, Error: m.Error}
		if len(m.KilledBy) > 0 {
			jm.KilledBy = m.KilledBy[0]
		}
		if m.Status == NotViable {
			jm.KilledBy = "(compiler)"
		}
		if jm.Status == "killed" && jm.Error == "" {
			jm.Error = "exit status 1"
		}
		rep.Mutants = append(rep.Mutants, jm)
	}
	return report.MarshalIndented(rep)
}

type junitSuite struct {
	XMLName xml.Name `xml:"testsuite"`
	Name    string   `xml:"name,attr"`
	GorgonStats
	Time      float64     `xml:"time,attr"`
	TestCases []junitCase `xml:"testcase"`
}

type junitCase struct {
	XMLName   xml.Name      `xml:"testcase"`
	Name      string        `xml:"name,attr"`
	Classname string        `xml:"classname,attr"`
	Time      float64       `xml:"time,attr"`
	Failure   *junitFailure `xml:"failure,omitempty"`
	Skipped   *junitSkipped `xml:"skipped,omitempty"`
}

type junitFailure struct {
	XMLName xml.Name `xml:"failure"`
	Message string   `xml:"message,attr"`
	Text    string   `xml:",chardata"`
}

type junitSkipped struct {
	XMLName xml.Name `xml:"skipped"`
	Message string   `xml:"message,attr"`
}

// GorgonJUnit encodes run as the junit output of Gorgon.
func GorgonJUnit(run *Run) ([]byte, error) {
	suite := junitSuite{Name: "Mutation Testing", GorgonStats: run.GorgonStats()}
	for i, m := range run.Mutants {
		tc := junitCase{Name: fmt.Sprintf("%s:%d:%d", filepath.Base(m.File), m.Line, m.Column), Classname: m.Type}
		if m.Status == Killed {
			tc.Time = m.Wall.Seconds()
		}
		info := fmt.Sprintf("Operator: %s\nFile: %s:%d\nMutant ID: %d", m.Type, m.File, m.Line, i+1)
		switch gorgonStatus(m.Status) {
		case "survived":
			tc.Failure = &junitFailure{Message: "Mutant survived", Text: info}
		case "timeout":
			tc.Failure = &junitFailure{Message: "Mutant timeout", Text: info}
		case "error":
			tc.Failure = &junitFailure{Message: "Execution error", Text: m.Error}
		case "untested":
			tc.Skipped = &junitSkipped{Message: "Package failed to compile or has no tests"}
		case "invalid":
			tc.Skipped = &junitSkipped{Message: "Mutant marked invalid"}
		}
		suite.TestCases = append(suite.TestCases, tc)
	}
	data, err := xml.MarshalIndent(suite, "", "  ")
	if err != nil {
		return nil, err
	}
	return append([]byte(xml.Header), data...), nil
}

func (g Gorgon) writeOutputs(run *Run, s GorgonStats) error {
	for _, spec := range g.Outputs {
		format, path, ok := strings.Cut(spec, ":")
		if !ok {
			return fmt.Errorf("outputs %q: want format:path", spec)
		}
		var data []byte
		var err error
		switch format {
		case "json":
			data, err = GorgonJSON(run)
		case "junit":
			data, err = GorgonJUnit(run)
		case "sarif":
			data, err = GorgonSARIF(run)
		case "html":
			if err = os.MkdirAll(path, 0o755); err == nil {
				err = os.WriteFile(filepath.Join(path, "index.html"), GorgonHTML(run, g.Threshold), 0o644)
			}
			if err != nil {
				return fmt.Errorf("failed to create output file: %w", err)
			}
			continue
		case "textfile":
			var b strings.Builder
			err = g.writeText(&b, run, s)
			data = []byte(b.String())
		default:
			return fmt.Errorf("outputs %q: the %s layout of Gorgon is not written in compat mode; run vxaudit -format %s for the native one", spec, format, format)
		}
		if err != nil {
			return err
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			return fmt.Errorf("failed to create output file: %w", err)
		}
	}
	switch g.Badge {
	case "json":
		return os.WriteFile("mutation-badge.json", gorgonBadge(s), 0o644)
	case "svg":
		return os.WriteFile("mutation-badge.svg", []byte(gorgonBadgeSVG(s.Score)), 0o644)
	}
	return nil
}

func badgeColor(score float64) string {
	switch {
	case score >= 80:
		return "#4c1"
	case score >= 60:
		return "#97ca00"
	case score >= 40:
		return "#dfb317"
	case score >= 20:
		return "#fe7d37"
	}
	return "#e05d44"
}

func gorgonBadge(s GorgonStats) []byte {
	out, _ := json.MarshalIndent(struct {
		SchemaVersion int    `json:"schemaVersion"`
		Label         string `json:"label"`
		Message       string `json:"message"`
		Color         string `json:"color"`
	}{1, "mutation", fmt.Sprintf("%.1f%%", s.Score), badgeColor(s.Score)}, "", "  ")
	return out
}

const tabWidth = 4

func (g Gorgon) textColumn(run *Run, m Mutant) int {
	if run.Source == nil {
		return m.Column
	}
	src := run.text(m.File)
	if m.Line < 1 || m.Line > src.lineCount() {
		return m.Column
	}
	line := src.line(m.Line - 1)
	col := m.Column
	for i := 0; i < min(m.Column-1, len(line)); i++ {
		if line[i] == '\t' {
			col += tabWidth - 1
		}
	}
	return col
}

func gorgonBadgeSVG(score float64) string {
	msg := fmt.Sprintf("%.1f%%", score)
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="120" height="20">
  <linearGradient id="b" x2="0" y2="100%%">
    <stop offset="0" stop-color="#bbb" stop-opacity=".1"/>
    <stop offset="1" stop-opacity=".1"/>
  </linearGradient>
  <mask id="a">
    <rect width="120" height="20" rx="3" fill="#fff"/>
  </mask>
  <g mask="url(#a)">
    <path fill="#555" d="M0 0h63v20H0z"/>
    <path fill="%s" d="M63 0h57v20H63z"/>
    <path fill="url(#b)" d="M0 0h120v20H0z"/>
  </g>
  <g fill="#fff" text-anchor="middle" font-family="DejaVu Sans,Verdana,Geneva,sans-serif" font-size="11">
    <text x="31.5" y="15" fill="#010101" fill-opacity=".3">mutation</text>
    <text x="31.5" y="14">mutation</text>
    <text x="90.5" y="15" fill="#010101" fill-opacity=".3">%s</text>
    <text x="90.5" y="14">%s</text>
  </g>
</svg>`, badgeColor(score), msg, msg)
}

type sarifText struct {
	Text string `json:"text"`
}

type sarifRule struct {
	ID               string    `json:"id"`
	Name             string    `json:"name"`
	ShortDescription sarifText `json:"shortDescription"`
}

type sarifRegion struct {
	StartLine   int `json:"startLine"`
	StartColumn int `json:"startColumn"`
}

type sarifLocation struct {
	PhysicalLocation struct {
		ArtifactLocation struct {
			URI string `json:"uri"`
		} `json:"artifactLocation"`
		Region sarifRegion `json:"region"`
	} `json:"physicalLocation"`
}

type sarifResult struct {
	RuleID    string          `json:"ruleId"`
	Message   sarifText       `json:"message"`
	Locations []sarifLocation `json:"locations"`
	Level     string          `json:"level"`
}

type sarifRun struct {
	Tool struct {
		Driver struct {
			Name  string      `json:"name"`
			Rules []sarifRule `json:"rules"`
		} `json:"driver"`
	} `json:"tool"`
	Results    []sarifResult `json:"results"`
	Properties GorgonStats   `json:"properties"`
}

// GorgonSARIF encodes the surviving mutants of run as the sarif output of Gorgon.
func GorgonSARIF(run *Run) ([]byte, error) {
	sr := sarifRun{Results: []sarifResult{}, Properties: run.GorgonStats()}
	sr.Tool.Driver.Name = "Gorgon"
	sr.Tool.Driver.Rules = []sarifRule{}
	seen := map[string]bool{}
	for _, m := range run.Mutants {
		if m.Status != Lived {
			continue
		}
		if !seen[m.Type] {
			seen[m.Type] = true
			sr.Tool.Driver.Rules = append(sr.Tool.Driver.Rules, sarifRule{ID: m.Type, Name: m.Type, ShortDescription: sarifText{"Mutation operator: " + m.Type}})
		}
		var loc sarifLocation
		loc.PhysicalLocation.ArtifactLocation.URI = m.File
		loc.PhysicalLocation.Region = sarifRegion{StartLine: m.Line, StartColumn: m.Column}
		sr.Results = append(sr.Results, sarifResult{
			RuleID: m.Type, Message: sarifText{fmt.Sprintf("Mutant survived: %s at line %d", m.Type, m.Line)},
			Locations: []sarifLocation{loc}, Level: "warning",
		})
	}
	doc := struct {
		Version string     `json:"version"`
		Runs    []sarifRun `json:"runs"`
	}{"2.1.0", []sarifRun{sr}}
	return report.MarshalIndented(doc)
}

// DirRule is one dir_rules entry of a Gorgon config.
type DirRule struct {
	Dir       string
	Whitelist []string
	Blacklist []string
}

func globMatch(pattern, file string) bool {
	pattern = strings.TrimSpace(pattern)
	if pattern == "" {
		return false
	}
	if ok, _ := path.Match(pattern, file); ok {
		return true
	}
	if ok, _ := path.Match(pattern, path.Base(file)); ok {
		return true
	}
	if strings.HasSuffix(pattern, "/**") {
		return strings.HasPrefix(file, strings.TrimSuffix(pattern, "**"))
	}
	return false
}

func underPrefix(file, prefix string) bool {
	prefix = strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(prefix), "./"), "/")
	if prefix == "." {
		return true
	}
	return prefix != "" && (file == prefix || strings.HasPrefix(file, prefix+"/"))
}

// Keeps reports whether the filters of the config let m be mutated: exclude, include, skip, skip_func and dir_rules.
func (g Gorgon) Keeps(m Mutant) bool {
	return g.Filter()(m)
}

// Filter is Keeps with the suppress list read once, for a caller that asks about many mutants.
func (g Gorgon) Filter() func(Mutant) bool {
	silenced := g.suppressions()
	return func(m Mutant) bool { return g.keeps(m, silenced) }
}

func (g Gorgon) keeps(m Mutant, silenced map[suppressKey]map[string]map[int]bool) bool {
	file := filepath.ToSlash(m.File)
	for _, p := range g.Exclude {
		if globMatch(p, file) {
			return false
		}
	}
	if len(g.Include) > 0 {
		found := false
		for _, p := range g.Include {
			found = found || globMatch(p, file)
		}
		if !found {
			return false
		}
	}
	for _, p := range g.Skip {
		if underPrefix(file, p) || globMatch(p, file) {
			return false
		}
	}
	for _, sf := range g.SkipFunc {
		name, fn, ok := strings.Cut(strings.TrimSpace(sf), ":")
		if ok && (file == name || strings.HasSuffix(file, "/"+name)) && skipsFunction(fn, m.Function) {
			return false
		}
	}
	if g.suppressed(m, silenced) {
		return false
	}
	return g.allowedByDirRules(file, GorgonOperator(m.Operator))
}

func skipsFunction(want, got string) bool {
	if want == got {
		return true
	}
	_, short, ok := strings.Cut(got, ".")
	return ok && want == short
}

func (g Gorgon) allowedByDirRules(file, op string) bool {
	best := -1
	var rule DirRule
	for _, r := range g.DirRules {
		if underPrefix(file, r.Dir) && len(strings.TrimSuffix(r.Dir, "/")) > best {
			best, rule = len(strings.TrimSuffix(r.Dir, "/")), r
		}
	}
	if best < 0 {
		return true
	}
	if len(rule.Whitelist) > 0 {
		return slices.Contains(rule.Whitelist, op)
	}
	return !slices.Contains(rule.Blacklist, "all") && !slices.Contains(rule.Blacklist, op)
}

// Filtered reports whether any file or operator filter is set.
func (g Gorgon) Filtered() bool {
	return len(g.Exclude)+len(g.Include)+len(g.Skip)+len(g.SkipFunc)+len(g.DirRules)+len(g.Suppress) > 0
}
