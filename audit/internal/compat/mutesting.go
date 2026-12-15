package compat

import (
	"bufio"
	"crypto/md5"
	"errors"
	"fmt"
	"github.com/versatile-sh/vxc/audit/internal/hostenv"
	"go/ast"
	"go/token"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

var mutestingNames = map[string]string{
	"arith": "arithmetic/base", "cond": "conditional/negated", "boundary": "expression/comparison",
	"invert-assignments": "arithmetic/assign_invert", "invert-bitwise": "arithmetic/bitwise",
	"branch-case": "branch/case", "branch-else": "branch/else", "branch-if": "branch/if",
	"expression-remove": "expression/remove", "loop-break": "loop/range_break", "loop-condition": "loop/condition",
	"numbers-decrementer": "numbers/decrementer", "numbers-incrementer": "numbers/incrementer",
	"statement-remove": "statement/remove", "invert-loopctrl": "loop/break",
	"remove-self-assignments": "arithmetic/assignment", "logic": "expression/comparison", "incdec": "numbers/incrementer",
}

// MutestingName names the go-mutesting mutator closest to one of our operator classes.
func MutestingName(class string) string {
	if n, ok := mutestingNames[class]; ok {
		return n
	}
	return class
}

// Mutesting holds the settings of a go-mutesting run that shape its output.
type Mutesting struct {
	Silent      bool
	JSON        bool
	HTML        bool
	NoExec      bool
	Debug       bool
	Verbose     bool
	Exec        string
	ExecTimeout int
	Host        hostenv.Env
	Blacklist   []string
	Match       string
}

// ParseMutesting reads the merged go-mutesting settings: flags by name and config keys prefixed with config:.
func ParseMutesting(set map[string][]string) Mutesting {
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
	timeout := 10
	if v := set["exec-timeout"]; len(v) > 0 {
		if n, err := strconv.Atoi(strings.TrimSpace(v[0])); err == nil {
			timeout = n
		}
	}
	first := func(k string) string {
		if v := set[k]; len(v) > 0 {
			return strings.TrimSpace(v[0])
		}
		return ""
	}
	return Mutesting{
		Debug: flag("debug"), Verbose: flag("verbose"), Exec: first("exec"), ExecTimeout: timeout, Blacklist: set["blacklist"], Match: first("match"),
		Silent: flag("config:silent_mode"),
		JSON:   flag("config:json_output"),
		HTML:   flag("html-output") || flag("config:html_output"),
		NoExec: flag("no-exec"),
	}
}

type mutestingStats struct {
	TotalMutantsCount    int64   `json:"totalMutantsCount"`
	KilledCount          int64   `json:"killedCount"`
	NotCoveredCount      int64   `json:"notCoveredCount"`
	EscapedCount         int64   `json:"escapedCount"`
	ErrorCount           int64   `json:"errorCount"`
	SkippedCount         int64   `json:"skippedCount"`
	TimeOutCount         int64   `json:"timeOutCount"`
	Msi                  float64 `json:"msi"`
	MutationCodeCoverage int64   `json:"mutationCodeCoverage"`
	CoveredCodeMsi       float64 `json:"coveredCodeMsi"`
}

type mutestingMutator struct {
	MutatorName        string `json:"mutatorName"`
	OriginalSourceCode string `json:"originalSourceCode"`
	MutatedSourceCode  string `json:"mutatedSourceCode"`
	OriginalFilePath   string `json:"originalFilePath"`
	OriginalStartLine  int64  `json:"originalStartLine"`
}

type mutestingMutant struct {
	Mutator       mutestingMutator `json:"mutator"`
	Diff          string           `json:"diff"`
	ProcessOutput string           `json:"processOutput,omitempty"`
}

type mutestingReport struct {
	Stats     mutestingStats    `json:"stats"`
	Escaped   []mutestingMutant `json:"escaped"`
	Timeouted []mutestingMutant `json:"timeouted"`
	Killed    []mutestingMutant `json:"killed"`
	Errored   []mutestingMutant `json:"errored"`
}

var frameLine = strings.Repeat("-", 150)

func mutestingVerdict(s Status) string {
	switch s {
	case Killed, TimedOut:
		return "PASS"
	case NotViable:
		return "SKIP"
	case Errored:
		return "UNKOWN"
	}
	return "FAIL"
}

// WriteMutesting prints the go-mutesting console report, writes report.json and returns the exit code, which is 0 after any finished run.
func (g Mutesting) WriteMutesting(stdout, stderr io.Writer, run *Run) int {
	out, errs := buffered(stdout, stderr)
	defer out.Flush()
	return g.report(out, errs, run)
}

func (g Mutesting) report(stdout *bufio.Writer, stderr io.Writer, run *Run) int {
	ApplyDirectives(run, FlavorMutesting)
	g.prepare(run)
	banned, err := g.loadBlacklist()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	say := func(format string, a ...any) {
		if !g.Silent && !g.NoExec {
			fmt.Fprintf(stdout, format, a...)
		}
	}
	if g.Verbose || g.Debug {
		for _, n := range MutestingList() {
			fmt.Fprintf(stdout, "Enable mutator %q\n", n)
		}
		fmt.Fprintf(stdout, "Save mutations into %q\n", mutationDir)
	}
	var rep mutestingLists
	counter := map[string]int{}
	seenFile := map[string]bool{}
	duplicated, compileErrors := 0, 0
	for _, m := range run.Mutants {
		if (g.Verbose || g.Debug) && !seenFile[m.File] {
			seenFile[m.File] = true
			fmt.Fprintf(stdout, "Mutate %q\n", m.File)
		}
		if g.Exec != "" {
			run.refresh(m.File)
		}
		change := mutationOf(run, m)
		var sum string
		if change.applied {
			sum = change.src.replacedChecksum(change.line, change.with)
		} else {
			sum = mutantChecksum([]byte(fmt.Sprintf("%s:%d:%d:%d:%d:%s:%s", m.File, m.Line, m.Column, m.EndLine, m.EndColumn, m.Operator, m.Replacement)))
		}
		name := fmt.Sprintf("%s/%s.%d", mutationDir, filepath.Base(m.File), counter[m.File])
		counter[m.File]++
		if banned[sum] {
			duplicated++
			if g.Debug {
				fmt.Fprintf(stdout, "%q is a duplicate, we ignore it\n", name)
			}
			continue
		}
		banned[sum] = true
		status := m.Status
		if g.Exec != "" {
			_ = stdout.Flush()
			status = g.runExec(stderr, run, m, change.text(), name)
		} else if status == NotViable {
			compileErrors++
			status = Killed
		}
		verdict := mutestingVerdict(status)
		out := fmt.Sprintf("%s %q with checksum %s\n", verdict, name, sum)
		if verdict == "UNKOWN" {
			out = fmt.Sprintf("UNKOWN exit code for %q with checksum %s\n", name, sum)
		}
		mu := mutestingEntry{mutation: change, name: m.Type, file: m.File, start: int64(m.Line), diff: change.diff(), output: out}
		switch verdict {
		case "PASS":
			rep.stats.KilledCount++
			rep.killed = append(rep.killed, mu)
		case "FAIL":
			rep.stats.EscapedCount++
			rep.escaped = append(rep.escaped, mu)
		case "SKIP":
			rep.stats.SkippedCount++
		default:
			rep.stats.ErrorCount++
			rep.errored = append(rep.errored, mu)
		}
		if g.Debug {
			fmt.Fprintf(stdout, "Mutator %s\nSave mutation into %q with checksum %s\n", m.Type, name, sum)
		}
		if verdict == "FAIL" {
			say("%s\n", mu.diff)
		}
		if !g.Silent && !g.NoExec {
			fmt.Fprint(stdout, out, frameLine, "\n")
		}
	}
	if compileErrors > 0 {
		fmt.Fprintf(stderr, "vxaudit: note: %d mutants do not compile; go-mutesting counts a failed build as a kill and so does this report, while vxaudit's own report keeps them as compile errors outside the score\n", compileErrors)
	}
	st := &rep.stats
	st.TotalMutantsCount = st.KilledCount + st.EscapedCount + st.ErrorCount + st.SkippedCount
	if st.TotalMutantsCount > 0 {
		st.Msi = float64(st.KilledCount+st.ErrorCount+st.SkippedCount) / float64(st.TotalMutantsCount)
	}
	if g.NoExec {
		fmt.Fprintln(stdout, "Cannot do a mutation testing summary since no exec command was executed.")
	} else if !g.Silent {
		fmt.Fprintf(stdout, "The mutation score is %f (%d passed, %d failed, %d duplicated, %d skipped, total is %d)\n",
			st.Msi, st.KilledCount, st.EscapedCount, duplicated, st.SkippedCount, st.TotalMutantsCount)
	}
	_ = stdout.Flush()
	err = rep.save("report.json")
	if err == nil && g.HTML {
		err = os.WriteFile("go-mutesting-report.html", rep.page(), 0o644)
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 3
	}
	if g.Verbose || g.Debug {
		fmt.Fprintln(stdout, "Save report into \"report.json\"")
	}
	return 0
}

const mutationDir = "/tmp/go-mutesting"

var checksumHash = md5.New

func mutantChecksum(b []byte) string {
	h := checksumHash()
	h.Write(b)
	return fmt.Sprintf("%x", h.Sum(nil))
}

func printedChecksum(file, mutated string) string {
	out, _, err := printSource(file, mutated)
	if err != nil {
		out = mutated
	}
	return mutantChecksum([]byte(out))
}

func (g Mutesting) loadBlacklist() (map[string]bool, error) {
	banned := map[string]bool{}
	for _, f := range g.Blacklist {
		data, err := os.ReadFile(f)
		if err != nil {
			return nil, fmt.Errorf("cannot read blacklist file %q: %v", f, err)
		}
		for _, line := range strings.Split(string(data), "\n") {
			if line == "" {
				continue
			}
			if len(line) != 32 {
				return nil, fmt.Errorf("%q is not a MD5 checksum", line)
			}
			banned[line] = true
		}
	}
	return banned, nil
}

func (g Mutesting) runExec(stderr io.Writer, run *Run, m Mutant, mutated, name string) Status {
	dir, err := os.MkdirTemp("", "vxaudit-mutesting-")
	if err != nil {
		fmt.Fprintln(stderr, err)
		return Errored
	}
	defer os.RemoveAll(dir)
	changed := filepath.Join(dir, filepath.Base(name))
	if err := os.WriteFile(changed, []byte(mutated), 0o644); err != nil {
		fmt.Fprintln(stderr, err)
		return Errored
	}
	parts := strings.Split(g.Exec, " ")
	cmd := exec.Command(parts[0], parts[1:]...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	cmd.Env = append(g.Host.List(),
		"MUTATE_CHANGED="+changed,
		fmt.Sprintf("MUTATE_DEBUG=%t", g.Debug),
		"MUTATE_ORIGINAL="+m.File,
		"MUTATE_PACKAGE="+filepath.Join(run.Root, filepath.Dir(m.File)),
		fmt.Sprintf("MUTATE_TIMEOUT=%d", g.ExecTimeout),
		fmt.Sprintf("MUTATE_VERBOSE=%t", g.Verbose),
	)
	err = cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return Killed
	case errors.As(err, &exit) && exit.ExitCode() == 1:
		return Lived
	case errors.As(err, &exit) && exit.ExitCode() == 2:
		return NotViable
	}
	return Errored
}

// MutestingList names the mutators go-mutesting lists with --list-mutators, in its order.
func MutestingList() []string {
	return []string{
		"arithmetic/assign_invert", "arithmetic/assignment", "arithmetic/base", "arithmetic/bitwise",
		"branch/case", "branch/else", "branch/if", "expression/comparison", "expression/remove",
		"loop/break", "loop/condition", "loop/range_break", "numbers/decrementer", "numbers/incrementer", "statement/remove",
	}
}

var rangeLoop = regexp.MustCompile(`\brange\b`)

func mutestingGenerates(m Mutant) bool {
	switch m.Operator {
	case "numbers-incrementer", "numbers-decrementer":
		if _, err := strconv.Atoi(m.Original); err == nil {
			return true
		}
		_, err := strconv.ParseFloat(m.Original, 64)
		return err == nil && !strings.ContainsAny(m.Original, "xXpP_")
	case "loop-break":
		return rangeLoop.MatchString(m.Original)
	}
	return true
}

type position struct{ line, col int }

func soleBranchStatements(run *Run, file string) map[position]bool {
	sole := map[position]bool{}
	if run.Source == nil {
		return sole
	}
	fset, parsed := run.text(file).syntax()
	if parsed == nil {
		return sole
	}
	ast.Inspect(parsed, func(n ast.Node) bool {
		var list []ast.Stmt
		switch v := n.(type) {
		case *ast.IfStmt:
			list = v.Body.List
		case *ast.CaseClause:
			list = v.Body
		}
		if len(list) == 1 {
			p := fset.Position(list[0].Pos())
			sole[position{p.Line, p.Column}] = true
		}
		return true
	})
	return sole
}

type fileLine struct {
	file string
	line int
}

type siteOf struct {
	file      string
	line, col int
	kind      string
}

func unviableMutestingSites(run *Run, have []Mutant) []Mutant {
	kinds := map[string]bool{}
	have1 := map[fileLine]bool{}
	seen := map[siteOf]bool{}
	files := map[string]bool{}
	for _, m := range have {
		kinds[m.Type] = true
		if m.Type == "branch/case" {
			have1[fileLine{m.File, m.Line}] = true
		}
		files[m.File] = true
		seen[siteOf{m.File, m.Line, m.Column, m.Type}] = true
	}
	var names []string
	for f := range files {
		names = append(names, f)
	}
	sort.Strings(names)
	var out []Mutant
	for _, f := range names {
		if run.Source == nil {
			break
		}
		fset, file := run.text(f).syntax()
		if file == nil {
			continue
		}
		emptyCase := false
		add := func(kind, op string, pos token.Pos, original string, status Status) {
			at := fset.Position(pos)
			key := siteOf{f, at.Line, at.Column, kind}
			if !kinds[kind] || seen[key] {
				return
			}
			seen[key] = true
			out = append(out, Mutant{File: f, Operator: op, Type: kind, Line: at.Line, Column: at.Column, EndLine: at.Line, EndColumn: at.Column + len(original), Original: original, Status: status})
		}
		for _, d := range file.Decls {
			gen, ok := d.(*ast.GenDecl)
			if !ok || gen.Tok != token.CONST {
				continue
			}
			ast.Inspect(gen, func(n ast.Node) bool {
				if v, ok := n.(*ast.BinaryExpr); ok {
					switch v.Op {
					case token.AND, token.OR, token.XOR, token.AND_NOT, token.SHL, token.SHR:
						add("arithmetic/bitwise", "invert-bitwise", v.OpPos, v.Op.String(), NotViable)
					}
				}
				return true
			})
		}
		ast.Inspect(file, func(n ast.Node) bool {
			switch v := n.(type) {
			case *ast.BinaryExpr:
				switch v.Op {
				case token.ADD, token.SUB, token.MUL, token.QUO, token.REM:
					add("arithmetic/base", "arith", v.OpPos, v.Op.String(), NotViable)
				}
			case *ast.CaseClause:
				if len(v.Body) == 0 {
					if !emptyCase {
						emptyCase = true
						add("branch/case", "branch-case", v.Colon, "case body", Lived)
					}
				} else if !have1[fileLine{f, fset.Position(v.Body[0].Pos()).Line}] {
					add("branch/case", "branch-case", v.Body[0].Pos(), "case body", NotViable)
				}
			}
			return true
		})
	}
	return out
}

type literalSet map[position]bool

func makeArgLiterals(run *Run, file string, cache map[string]literalSet) literalSet {
	if set, ok := cache[file]; ok {
		return set
	}
	set := literalSet{}
	cache[file] = set
	if run.Source == nil {
		return set
	}
	fset, f := run.text(file).syntax()
	if f == nil {
		return set
	}
	var collect func(e ast.Expr)
	collect = func(e ast.Expr) {
		switch v := e.(type) {
		case *ast.BasicLit:
			if v.Kind == token.INT {
				p := fset.Position(v.Pos())
				set[position{p.Line, p.Column}] = true
			}
		case *ast.BinaryExpr:
			collect(v.X)
			collect(v.Y)
		case *ast.CallExpr:
			for _, a := range v.Args {
				collect(a)
			}
		case *ast.ParenExpr:
			collect(v.X)
		case *ast.UnaryExpr:
			collect(v.X)
		}
	}
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) < 2 {
			return true
		}
		if id, ok := call.Fun.(*ast.Ident); !ok || id.Name != "make" {
			return true
		}
		switch call.Args[0].(type) {
		case *ast.ArrayType, *ast.MapType, *ast.Ident:
			collect(call.Args[1])
			if len(call.Args) > 2 {
				collect(call.Args[2])
			}
			return false
		}
		return true
	})
	return set
}

func (g Mutesting) prepare(run *Run) {
	branches := false
	for _, m := range run.Mutants {
		branches = branches || m.Operator == "branch-if" || m.Operator == "branch-else" || m.Operator == "branch-case"
	}
	kept := run.Mutants[:0]
	makeArgs := map[string]literalSet{}
	sole := map[string]map[position]bool{}
	names := MutestingList()
	for _, m := range run.Mutants {
		if (m.Operator == "numbers-incrementer" || m.Operator == "numbers-decrementer") && makeArgLiterals(run, m.File, makeArgs)[position{m.Line, m.Column}] {
			continue
		}
		if branches && m.Operator == "statement-remove" {
			if sole[m.File] == nil {
				sole[m.File] = soleBranchStatements(run, m.File)
			}
			if sole[m.File][position{m.Line, m.Column}] {
				continue
			}
		}
		if mutestingGenerates(m) {
			m.Type = MutestingName(m.Operator)
			if slices.Contains(names, m.Type) {
				kept = append(kept, m)
			}
		}
	}
	run.Mutants = kept
	if run.DiffRef == "" {
		run.Mutants = append(run.Mutants, unviableMutestingSites(run, run.Mutants)...)
	}
	rank := map[string]int{}
	for i, n := range names {
		rank[n] = i
	}
	sortMutants(run.Mutants, func(a, b *Mutant) int {
		if c := strings.Compare(a.File, b.File); c != 0 {
			return c
		}
		if a.Type != b.Type {
			return rank[a.Type] - rank[b.Type]
		}
		if a.Line != b.Line {
			return a.Line - b.Line
		}
		return a.Column - b.Column
	})
}
