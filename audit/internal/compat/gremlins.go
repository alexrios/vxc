package compat

import (
	"bufio"
	"fmt"
	"go/ast"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/versatile-sh/vxc/audit/report"
)

var gremlinsTypes = []struct {
	class string
	name  string
	key   string
}{
	{"arith", "ARITHMETIC_BASE", "arithmetic-base"},
	{"boundary", "CONDITIONALS_BOUNDARY", "conditionals-boundary"},
	{"cond", "CONDITIONALS_NEGATION", "conditionals-negation"},
	{"incdec", "INCREMENT_DECREMENT", "increment-decrement"},
	{"invert-assignments", "INVERT_ASSIGNMENTS", "invert-assignments"},
	{"invert-bitwise", "INVERT_BITWISE", "invert-bitwise"},
	{"invert-bwassign", "INVERT_BWASSIGN", "invert-bwassign"},
	{"logic", "INVERT_LOGICAL", "invert-logical"},
	{"invert-loopctrl", "INVERT_LOOPCTRL", "invert-loopctrl"},
	{"invert-negatives", "INVERT_NEGATIVES", "invert-negatives"},
	{"remove-self-assignments", "REMOVE_SELF_ASSIGNMENTS", "remove-self-assignments"},
}

const (
	gremlinsOK              = 0
	gremlinsFailed          = 1
	gremlinsEfficacy        = 10
	gremlinsCoverage        = 11
	gremlinsFailOn          = 12
	gremlinsMutantLived     = 13
	gremlinsMutantNotCover  = 14
	gremlinsMutantTimedOut  = 15
	gremlinsMutantNotViable = 16
	gremlinsMutantErrored   = 17
	gremlinsMutantSkipped   = 18
	gremlinsDiffUnmatched   = 20
	gremlinsNoVerdict       = 19
	gremlinsInterrupted     = 130
)

var gremlinsStatusNames = map[Status]string{
	Killed: "KILLED", Lived: "LIVED", NotCovered: "NOT COVERED", TimedOut: "TIMED OUT",
	NotViable: "NOT VIABLE", Skipped: "SKIPPED", Errored: "ERRORED", Runnable: "RUNNABLE",
}

var gremlinsLetters = map[byte]Status{
	'l': Lived, 'c': NotCovered, 't': TimedOut, 'k': Killed, 'v': NotViable, 's': Skipped, 'r': Runnable, 'e': Errored,
}

// GremlinsClass names the gremlins mutator type of one of our operator classes, or "" when it has none.
func GremlinsClass(class string) string {
	for _, t := range gremlinsTypes {
		if t.class == class {
			return t.name
		}
	}
	return ""
}

// Gremlins holds the settings of a gremlins run that shape its output and exit code.
type Gremlins struct {
	Silent             bool
	DryRun             bool
	Output             string
	CIOutput           string
	OutputStatuses     string
	OutputDiffStatuses string
	ThresholdEfficacy  float64
	ThresholdMCover    float64
	FailOn             []string
	ExcludeFiles       []*regexp.Regexp
	MutantIDs          []string
	Diff               string
	TestSelection      bool
	Enabled            map[string]bool
}

var gremlinsDefaults = map[string]bool{
	"arithmetic-base": true, "conditionals-boundary": true, "conditionals-negation": true,
	"increment-decrement": true, "invert-negatives": true,
}

// ParseGremlins reads the merged gremlins settings, keyed as in .gremlins.yaml with dots, such as unleash.threshold.efficacy.
func ParseGremlins(set map[string][]string) (Gremlins, error) {
	g := Gremlins{Enabled: map[string]bool{}}
	for _, t := range gremlinsTypes {
		g.Enabled[t.class] = gremlinsDefaults[t.key]
	}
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
	g.Silent, g.DryRun = flag("silent"), flag("unleash.dry-run")
	g.TestSelection = flag("unleash.test-selection")
	g.Output, g.CIOutput = first("unleash.output"), first("unleash.ci-output")
	g.OutputStatuses, g.OutputDiffStatuses = first("unleash.output-statuses"), first("unleash.output-diff-statuses")
	g.Diff = first("unleash.diff")
	var err error
	if g.ThresholdEfficacy, err = percent(first("unleash.threshold.efficacy"), "threshold-efficacy"); err != nil {
		return g, err
	}
	if g.ThresholdMCover, err = percent(first("unleash.threshold.mutant-coverage"), "threshold-mcover"); err != nil {
		return g, err
	}
	if g.FailOn, err = failOn(first("unleash.fail-on")); err != nil {
		return g, err
	}
	for _, v := range set["unleash.exclude-files"] {
		re, err := regexp.Compile(strings.TrimSpace(v))
		if err != nil {
			return g, fmt.Errorf("exclude-files %q: %w", v, err)
		}
		g.ExcludeFiles = append(g.ExcludeFiles, re)
	}
	for _, v := range set["unleash.mutant"] {
		for _, id := range strings.Split(v, ",") {
			if id = strings.TrimSpace(id); id != "" {
				g.MutantIDs = append(g.MutantIDs, id)
			}
		}
	}
	for _, t := range gremlinsTypes {
		if v, ok := set["mutants."+t.key+".enabled"]; ok {
			b, perr := strconv.ParseBool(strings.TrimSpace(strings.Join(v, "")))
			g.Enabled[t.class] = perr != nil || b
		}
	}
	return g, checkLetters(g)
}

func checkLetters(g Gremlins) error {
	for _, c := range []byte(g.OutputStatuses) {
		if _, ok := gremlinsLetters[c]; !ok {
			return fmt.Errorf("output-statuses: %q is not one of l c t k v s r e", string(c))
		}
	}
	for _, c := range []byte(g.OutputDiffStatuses) {
		if c != 'l' && c != 'k' {
			return fmt.Errorf("output-diff-statuses: %q is not l or k", string(c))
		}
	}
	return nil
}

func percent(v, name string) (float64, error) {
	if v == "" {
		return 0, nil
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || f < 0 || f > 100 {
		return 0, fmt.Errorf("%s %q: want a percent from 0 to 100", name, v)
	}
	return f, nil
}

func failOn(v string) ([]string, error) {
	var out []string
	for _, s := range strings.Split(v, ",") {
		s = strings.TrimSpace(s)
		switch s {
		case "":
		case "timed-out", "errored":
			out = append(out, s)
		default:
			return nil, fmt.Errorf("fail-on %q: want timed-out or errored", s)
		}
	}
	return out, nil
}

// Prepare filters, labels and orders the mutants of run the way gremlins does: excluded files dropped, types and IDs set.
func (g Gremlins) Prepare(run *Run) {
	kept := make([]Mutant, 0, len(run.Mutants))
	drops := map[string]bool{}
	for i := range run.Mutants {
		m := &run.Mutants[i]
		drop, known := drops[m.File]
		if !known {
			drop = g.excluded(m.File)
			drops[m.File] = drop
		}
		class := GremlinsClass(m.Operator)
		if drop || class == "" || !g.Enabled[m.Operator] {
			continue
		}
		kept = append(kept, *m)
		m = &kept[len(kept)-1]
		m.Type = class
		if run.DryRun && m.Status != NotCovered && !m.Outside {
			m.Status = Runnable
		}
	}
	if run.DiffRef == "" && g.Enabled["arith"] {
		sites := unviableArithSites(run, kept)
		kept = slices.Grow(kept, len(sites))
		for _, m := range sites {
			if run.DryRun && m.Status != NotCovered {
				m.Status = Runnable
			}
			m.Type = GremlinsClass(m.Operator)
			kept = append(kept, m)
		}
	}
	sortByPosition(kept, func(m *Mutant) int { return gremlinsRank(m.Operator) })
	counts := map[string]*int{}
	var key []byte
	for i := range kept {
		m := &kept[i]
		key = append(append(key[:0], m.File...), ':')
		key = append(append(key, gremlinsFunction(m.Function)...), ':')
		key = append(key, m.Type...)
		n := counts[string(key)]
		if n == nil {
			n = new(int)
			counts[string(key)] = n
		}
		*n++
		m.ID = string(strconv.AppendInt(append(key, '#'), int64(*n), 10))
	}
	run.Mutants = kept
}

// Excluded reports whether the exclude-files patterns drop file.
func (g Gremlins) Excluded(file string) bool { return g.excluded(file) }

func (g Gremlins) excluded(file string) bool {
	for _, re := range g.ExcludeFiles {
		if re.MatchString(file) {
			return true
		}
	}
	return false
}

func gremlinsRank(class string) int {
	for i, t := range gremlinsTypes {
		if t.class == class {
			return i
		}
	}
	return len(gremlinsTypes)
}

func gremlinsFunction(fn string) string {
	fn = strings.TrimPrefix(fn, "const ")
	if i := strings.Index(fn, ")."); i > 0 && strings.HasPrefix(fn, "(") {
		return strings.TrimPrefix(fn[1:i], "*") + fn[i+1:]
	}
	return fn
}

// Efficacy is killed / (killed + lived) as a percent, 0 when nothing was killed.
func (r *Run) Efficacy() float64 {
	k, l := r.count(Killed), r.count(Lived)
	if k == 0 {
		return 0
	}
	return float64(k) / float64(k+l) * 100
}

// MutantCoverage is the share of reached mutants, or the runnable share in a dry run.
func (r *Run) MutantCoverage() float64 {
	if r.DryRun {
		run, nc := r.count(Runnable), r.count(NotCovered)
		if run == 0 {
			return 0
		}
		return float64(run) / float64(run+nc) * 100
	}
	k, l, nc := r.count(Killed), r.count(Lived), r.count(NotCovered)
	if k+l == 0 {
		return 0
	}
	return float64(k+l) / float64(k+l+nc) * 100
}

// WriteGremlins prints the console report of gremlins and returns the exit code it would use.
func (g Gremlins) WriteGremlins(stdout, stderr io.Writer, run *Run) int {
	out, errs := buffered(stdout, stderr)
	defer out.Flush()
	return g.report(out, errs, run)
}

func (g Gremlins) report(stdout *bufio.Writer, stderr io.Writer, run *Run) int {
	ApplyDirectives(run, FlavorGremlins)
	g.Prepare(run)
	if len(g.MutantIDs) > 0 {
		return g.writeSelected(stdout, stderr, run)
	}
	say := func(format string, a ...any) {
		if !g.Silent {
			fmt.Fprintf(stdout, format, a...)
		}
	}
	say("Starting...\n")
	if run.DiffRef != "" {
		if len(g.FailOn) == 0 {
			say("Warning: --diff without --fail-on: the run can pass while changed mutants time out or error\n")
		}
		say("Gathering files diff...\n")
		if len(run.DiffUnmatched) > 0 {
			fmt.Fprintf(stderr, "\nThe diff changed Go files, but none of them is in the run: %s\n", strings.Join(run.DiffUnmatched, ", "))
			return gremlinsDiffUnmatched
		}
		if run.DiffEmpty {
			say("No changes against %s: no mutant will be tested.\n", run.DiffRef)
		}
	}
	say("Gathering coverage... done in %s\n", run.CoverElapsed)
	if run.Interrupted {
		say("\nShutting down gracefully...\n")
		if !g.Silent {
			for i := range run.Mutants {
				m := run.Mutants[i]
				if m.Status != Killed && m.Status != Lived && m.Status != NotCovered && m.Status != NotViable && m.Status != TimedOut {
					m.Status = Skipped
				}
				g.printMutant(stdout, run, &m)
			}
		}
		fmt.Fprintln(stderr, "ERROR: run interrupted: context canceled")
		return gremlinsInterrupted
	}
	if len(run.Mutants) == 0 {
		say("No mutant was tested.\n")
		return g.interrupted(run, gremlinsOK)
	}
	if !g.Silent {
		for i := range run.Mutants {
			g.printMutant(stdout, run, &run.Mutants[i])
		}
	}
	say("\n")
	if run.DryRun {
		say("Dry run completed in %s\n", Humanize(run.Elapsed))
		say("Runnable: %d, Not covered: %d\n", run.count(Runnable), run.count(NotCovered))
		say("Mutator coverage: %.2f%%\n", run.MutantCoverage())
	} else {
		say("Mutation testing completed in %s\n", Humanize(run.Elapsed))
		say("Killed: %d, Lived: %d, Not covered: %d\n", run.count(Killed), run.count(Lived), run.count(NotCovered))
		say("Timed out: %d, Not viable: %d, Skipped: %d, Errored: %d\n", run.count(TimedOut), run.count(NotViable), run.count(Skipped), run.count(Errored))
		say("Test efficacy: %.2f%%\n", run.Efficacy())
		say("Mutator coverage: %.2f%%\n", run.MutantCoverage())
		if run.count(Killed)+run.count(Lived)+run.count(TimedOut)+run.count(Errored)+run.count(NotViable) == 0 {
			say("No mutant was tested.\n")
		}
	}
	_ = stdout.Flush()
	if err := g.writeFiles(run); err != nil {
		fmt.Fprintf(stderr, "ERROR: %v\n", err)
		return gremlinsFailed
	}
	return g.interrupted(run, g.assess(stderr, run))
}

func (g Gremlins) interrupted(run *Run, code int) int {
	if run.Interrupted {
		return gremlinsInterrupted
	}
	return code
}

func (g Gremlins) assess(stderr io.Writer, run *Run) int {
	if run.DryRun {
		return gremlinsOK
	}
	k, l := run.count(Killed), run.count(Lived)
	if k+l == 0 && run.count(TimedOut)+run.count(Errored)+run.count(NotViable) > 0 {
		return gremlinsNoVerdict
	}
	if run.Efficacy() < g.ThresholdEfficacy {
		fmt.Fprintln(stderr, "ERROR: below efficacy-threshold")
		fmt.Fprintf(stderr, "vxaudit: note: %d killed, %d lived, %d not covered; vxaudit counts a kill only when a test fails on the mutant (-recheck targeted), so a threshold set against gremlins' number can sit above ours: measure once with `vxaudit -mutate -update-baseline` and set the threshold from that score (vxaudit migrate suggests it).\n", k, l, run.count(NotCovered))
		return gremlinsEfficacy
	}
	if run.MutantCoverage() < g.ThresholdMCover {
		fmt.Fprintln(stderr, "ERROR: below mutant coverage-threshold")
		return gremlinsCoverage
	}
	for _, f := range g.FailOn {
		st := TimedOut
		if f == "errored" {
			st = Errored
		}
		if run.count(st) > 0 {
			fmt.Fprintf(stderr, "ERROR: mutants ended %s\n", gremlinsStatusNames[st])
			return gremlinsFailOn
		}
	}
	return gremlinsOK
}

func (g Gremlins) shown(s Status) bool {
	if g.OutputStatuses == "" {
		return true
	}
	for _, c := range []byte(g.OutputStatuses) {
		if gremlinsLetters[c] == s {
			return true
		}
	}
	return false
}

func (g Gremlins) diffShown(s Status) bool {
	for _, c := range []byte(g.OutputDiffStatuses) {
		if gremlinsLetters[c] == s {
			return true
		}
	}
	return false
}

func padStatus(s Status) string {
	return strings.Repeat(" ", max(12-len(gremlinsStatusNames[s]), 0))
}

func (g Gremlins) printMutant(w *bufio.Writer, run *Run, m *Mutant) {
	if !g.shown(m.Status) {
		return
	}
	pad := padStatus(m.Status)
	b := append(append(w.AvailableBuffer(), pad...), gremlinsStatusNames[m.Status]...)
	b = append(append(append(b, ' '), m.Type...), " at "...)
	b = strconv.AppendInt(append(append(b, m.File...), ':'), int64(m.Line), 10)
	b = strconv.AppendInt(append(b, ':'), int64(m.Column), 10)
	_, _ = w.Write(append(append(append(b, " ["...), m.ID...), "]\n"...))
	if m.Status == Lived && g.TestSelection && len(m.Covering) > 0 {
		shown, extra := m.Covering, ""
		if len(shown) > 5 {
			shown, extra = shown[:5], fmt.Sprintf(" (+%d more)", len(m.Covering)-5)
		}
		fmt.Fprintf(w, "%s  not caught by: %s%s\n", pad, strings.Join(shown, ", "), extra)
	}
	if g.diffShown(m.Status) {
		writeSnippet(w, run, m, pad)
	}
}

func writeSnippet(w *bufio.Writer, run *Run, m *Mutant, pad string) {
	if run.Source == nil || m.Line < 1 || m.Replacement == "" {
		return
	}
	src := run.text(m.File)
	at := m.Line - 1
	if at >= src.lineCount() {
		return
	}
	end := min(m.Line+3, src.lineCount())
	start := min(max(m.Line-4, 0), end)
	if end > start && src.line(end-1) == "" && end-1 != at {
		end--
	}
	mutated, ok := spliceLine(src.line(at), *m)
	if !ok {
		return
	}
	put := func(mark, line string) {
		for _, part := range [...]string{pad, mark, line, "\n"} {
			_, _ = w.WriteString(part)
		}
	}
	for i := start; i < end; i++ {
		if i == at {
			put("-", src.line(i))
			put("+", mutated)
			continue
		}
		put(" ", src.line(i))
	}
}

func spliceLine(line string, m Mutant) (string, bool) {
	if m.Column < 1 || m.EndLine != m.Line || m.EndColumn < m.Column || m.EndColumn-1 > len(line) {
		return "", false
	}
	return line[:m.Column-1] + m.Replacement + line[m.EndColumn-1:], true
}

type gremlinsFile struct {
	FileName  string             `json:"file_name"`
	Mutations []gremlinsMutation `json:"mutations"`
}

type gremlinsMutation struct {
	ID        string `json:"id,omitempty"`
	Type      string `json:"type"`
	Status    string `json:"status"`
	Line      int    `json:"line"`
	Column    int    `json:"column"`
	EndLine   int    `json:"end_line"`
	EndColumn int    `json:"end_column"`
}

type gremlinsReport struct {
	GoModule          string           `json:"go_module"`
	Files             []gremlinsFile   `json:"files"`
	TestEfficacy      float64          `json:"test_efficacy"`
	MutationsCoverage float64          `json:"mutations_coverage"`
	MutantsTotal      int              `json:"mutants_total"`
	MutantsKilled     int              `json:"mutants_killed"`
	MutantsLived      int              `json:"mutants_lived"`
	MutantsNotViable  int              `json:"mutants_not_viable"`
	MutantsNotCovered int              `json:"mutants_not_covered"`
	ElapsedTime       float64          `json:"elapsed_time"`
	Statistics        gremlinsStatsOut `json:"mutator_statistics"`
	BaselineVerified  bool             `json:"baseline_verified"`
}

type gremlinsStatsOut struct {
	ArithmeticBase           int `json:"arithmetic_base,omitempty"`
	ConditionalsNegation     int `json:"conditionals_negation,omitempty"`
	ConditionalsBoundary     int `json:"conditionals_boundary,omitempty"`
	IncrementDecrement       int `json:"increment_decrement,omitempty"`
	InvertAssignments        int `json:"invert_assignments,omitempty"`
	InvertBitwise            int `json:"invert_bitwise,omitempty"`
	InvertBitwiseAssignments int `json:"invert_bitwise_assignments,omitempty"`
	InvertLogical            int `json:"invert_logical,omitempty"`
	InvertLoopCtrl           int `json:"invert_loop_ctrl,omitempty"`
	InvertNegatives          int `json:"invert_negatives,omitempty"`
	RemoveSelfAssignments    int `json:"remove_self_assignments,omitempty"`
}

// GremlinsJSON encodes run in the --output schema of gremlins, compact like the peer, with files in name order.
func (g Gremlins) GremlinsJSON(run *Run) ([]byte, error) {
	rep := gremlinsReport{
		GoModule:          run.Module,
		Files:             []gremlinsFile{},
		TestEfficacy:      run.Efficacy(),
		MutationsCoverage: run.MutantCoverage(),
		MutantsTotal:      run.count(Lived) + run.count(Killed) + run.count(NotViable),
		MutantsKilled:     run.count(Killed),
		MutantsLived:      run.count(Lived),
		MutantsNotViable:  run.count(NotViable),
		MutantsNotCovered: run.count(NotCovered),
		ElapsedTime:       run.Elapsed.Seconds(),
		BaselineVerified:  true,
	}
	index := map[string]int{}
	for k := range run.Mutants {
		m := &run.Mutants[k]
		i, ok := index[m.File]
		if !ok {
			rep.Files = append(rep.Files, gremlinsFile{FileName: m.File})
			i = len(rep.Files) - 1
			index[m.File] = i
		}
		rep.Files[i].Mutations = append(rep.Files[i].Mutations, gremlinsMutation{
			ID: m.ID, Type: m.Type, Status: gremlinsStatusNames[m.Status],
			Line: m.Line, Column: m.Column, EndLine: m.EndLine, EndColumn: m.EndColumn,
		})
		rep.Statistics.add(m.Operator)
	}
	return report.MarshalCompact(rep)
}

func (s *gremlinsStatsOut) add(class string) {
	switch class {
	case "arith":
		s.ArithmeticBase++
	case "cond":
		s.ConditionalsNegation++
	case "boundary":
		s.ConditionalsBoundary++
	case "incdec":
		s.IncrementDecrement++
	case "invert-assignments":
		s.InvertAssignments++
	case "invert-bitwise":
		s.InvertBitwise++
	case "invert-bwassign":
		s.InvertBitwiseAssignments++
	case "logic":
		s.InvertLogical++
	case "invert-loopctrl":
		s.InvertLoopCtrl++
	case "invert-negatives":
		s.InvertNegatives++
	case "remove-self-assignments":
		s.RemoveSelfAssignments++
	}
}

// GremlinsCI returns the key=value lines of --ci-output; report is the absolute path of the JSON file or empty.
func GremlinsCI(run *Run, report string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "test-efficacy=%.2f\n", run.Efficacy())
	fmt.Fprintf(&b, "mutations-coverage=%.2f\n", run.MutantCoverage())
	fmt.Fprintf(&b, "mutants-total=%d\n", run.count(Lived)+run.count(Killed)+run.count(NotViable))
	fmt.Fprintf(&b, "mutants-killed=%d\n", run.count(Killed))
	fmt.Fprintf(&b, "mutants-lived=%d\n", run.count(Lived))
	fmt.Fprintf(&b, "mutants-not-covered=%d\n", run.count(NotCovered))
	fmt.Fprintf(&b, "mutants-not-viable=%d\n", run.count(NotViable))
	if report != "" {
		fmt.Fprintf(&b, "report=%s\n", report)
	}
	return b.String()
}

func (g Gremlins) writeFiles(run *Run) error {
	abs := ""
	if g.Output != "" {
		data, err := g.GremlinsJSON(run)
		if err != nil {
			return err
		}
		if err := os.WriteFile(g.Output, data, 0o666); err != nil {
			return fmt.Errorf("impossible to write the --output file: %w", err)
		}
		if abs, err = filepath.Abs(g.Output); err != nil {
			return err
		}
	}
	if g.CIOutput == "" {
		return nil
	}
	f, err := os.OpenFile(g.CIOutput, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o666)
	if err != nil {
		return fmt.Errorf("impossible to write the --ci-output file: %w", err)
	}
	_, werr := f.WriteString(GremlinsCI(run, abs))
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	return werr
}

func (g Gremlins) writeSelected(stdout *bufio.Writer, stderr io.Writer, run *Run) int {
	var picked []Mutant
	for _, id := range g.MutantIDs {
		var hits []Mutant
		for _, m := range run.Mutants {
			if strings.HasPrefix(m.ID, id) {
				hits = append(hits, m)
			}
		}
		if len(hits) != 1 {
			fmt.Fprintf(stderr, "ERROR: mutant id %q matches %d mutants\n", id, len(hits))
			return gremlinsFailed
		}
		picked = append(picked, hits[0])
	}
	run.Mutants = picked
	if !g.Silent {
		fmt.Fprintln(stdout, "Starting...")
		for i := range picked {
			g.printMutant(stdout, run, &picked[i])
		}
		fmt.Fprintln(stdout)
		g.summary(stdout, run)
	}
	_ = stdout.Flush()
	if err := g.writeFiles(run); err != nil {
		fmt.Fprintf(stderr, "ERROR: %v\n", err)
		return gremlinsFailed
	}
	code := selectedExit(run)
	if msg, ok := selectedMessages[code]; ok {
		fmt.Fprintf(stderr, "ERROR: %s\n", msg)
	}
	return code
}

var selectedMessages = map[int]string{
	gremlinsMutantLived: "a mutant lived", gremlinsMutantNotCover: "a mutant is not covered", gremlinsMutantTimedOut: "a mutant timed out",
	gremlinsMutantNotViable: "a mutant is not viable", gremlinsMutantErrored: "a mutant errored", gremlinsMutantSkipped: "a mutant was skipped",
}

func (g Gremlins) summary(w io.Writer, run *Run) {
	fmt.Fprintf(w, "Mutation testing completed in %s\n", Humanize(run.Elapsed))
	fmt.Fprintf(w, "Killed: %d, Lived: %d, Not covered: %d\n", run.count(Killed), run.count(Lived), run.count(NotCovered))
	fmt.Fprintf(w, "Timed out: %d, Not viable: %d, Skipped: %d, Errored: %d\n", run.count(TimedOut), run.count(NotViable), run.count(Skipped), run.count(Errored))
	fmt.Fprintf(w, "Test efficacy: %.2f%%\n", run.Efficacy())
	fmt.Fprintf(w, "Mutator coverage: %.2f%%\n", run.MutantCoverage())
}

func selectedExit(run *Run) int {
	order := []struct {
		st   Status
		code int
	}{
		{Errored, gremlinsMutantErrored}, {TimedOut, gremlinsMutantTimedOut}, {NotViable, gremlinsMutantNotViable},
		{Skipped, gremlinsMutantSkipped}, {NotCovered, gremlinsMutantNotCover}, {Lived, gremlinsMutantLived},
	}
	for _, o := range order {
		if run.count(o.st) > 0 {
			return o.code
		}
	}
	return gremlinsOK
}

var arithFlips = map[token.Token]string{token.ADD: "-", token.SUB: "+", token.MUL: "/", token.QUO: "*", token.REM: "*"}

func unviableArithSites(run *Run, have []Mutant) []Mutant {
	if run.Source == nil {
		return nil
	}
	byFile := map[string]*arithFile{}
	var names []string
	for i := range have {
		m := &have[i]
		f := byFile[m.File]
		if f == nil {
			f = &arithFile{seen: map[position]bool{}}
			byFile[m.File] = f
			names = append(names, m.File)
		}
		f.have = append(f.have, lineStatus{m.Line, m.Status})
		if m.Operator == "arith" {
			f.seen[position{m.Line, m.Column}] = true
		}
	}
	sort.Strings(names)
	var out []Mutant
	for _, f := range names {
		if fset, file := run.text(f).syntax(); file != nil {
			out = append(out, arithSitesOf(fset, file, f, byFile[f])...)
		}
	}
	return out
}

type lineStatus struct {
	line   int
	status Status
}

type arithFile struct {
	seen map[position]bool
	have []lineStatus
}

func arithSitesOf(fset *token.FileSet, file *ast.File, name string, known *arithFile) []Mutant {
	var out []Mutant
	for _, decl := range file.Decls {
		function, constant := "", false
		switch d := decl.(type) {
		case *ast.FuncDecl:
			function = d.Name.Name
		case *ast.GenDecl:
			constant = d.Tok == token.CONST
		}
		var blocks []*ast.BlockStmt
		ast.Inspect(decl, func(n ast.Node) bool {
			switch v := n.(type) {
			case *ast.BlockStmt:
				blocks = append(blocks, v)
			case *ast.BinaryExpr:
				flip, ok := arithFlips[v.Op]
				if !ok {
					return true
				}
				at := fset.Position(v.OpPos)
				key := position{at.Line, at.Column}
				if known.seen[key] {
					return true
				}
				known.seen[key] = true
				status := NotViable
				if constant || !blockReached(fset, blocks, v.Pos(), known.have) {
					status = NotCovered
				}
				out = append(out, Mutant{File: name, Function: function, Operator: "arith", Line: at.Line, Column: at.Column, EndLine: at.Line, EndColumn: at.Column + len(v.Op.String()), Original: v.Op.String(), Replacement: flip, Status: status})
			}
			return true
		})
	}
	return out
}

func blockReached(fset *token.FileSet, blocks []*ast.BlockStmt, pos token.Pos, have []lineStatus) bool {
	var inner *ast.BlockStmt
	for _, b := range blocks {
		if b.Pos() <= pos && pos < b.End() {
			inner = b
		}
	}
	if inner == nil {
		return false
	}
	from, to := fset.Position(inner.Pos()).Line+1, fset.Position(inner.End()).Line-1
	if len(inner.List) > 0 {
		from = fset.Position(inner.List[0].Pos()).Line
	}
	reached, any := false, false
	for _, m := range have {
		if m.line >= from && m.line <= to {
			any = true
			reached = reached || m.status != NotCovered
		}
	}
	if any {
		return reached
	}
	return blocks[0] == inner
}
