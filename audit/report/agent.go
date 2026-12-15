package report

import (
	"bufio"
	"fmt"
	"io"
	"slices"
	"strings"
)

// Task is one actionable item of the AI handoff: where it is, why it matters and the instruction to give an agent.
type Task struct {
	Kind         string `json:"kind"`
	Rule         string `json:"rule"`
	File         string `json:"file"`
	Line         int    `json:"line"`
	Test         string `json:"test"`
	Function     string `json:"function"`
	Why          string `json:"why"`
	Prompt       string `json:"prompt"`
	Evidence     string `json:"evidence"`
	ExpectedGain string `json:"expected_gain"`
}

// WriteAgent writes one JSON task per line, ordered by expected CI gain: deletion candidates by wall time, pseudo-tested
// functions, error findings, then the rest.
func WriteAgent(w io.Writer, r *Report) error {
	return WriteAgentWith(w, r, RenderOptions{})
}

// WriteAgentWith is WriteAgent at the detail level of opts: summary is one summary task, full adds a task per killed mutant.
func WriteAgentWith(w io.Writer, r *Report, opts RenderOptions) error {
	out := bufio.NewWriterSize(w, 1<<16)
	tasks := agentTasks(r)
	if opts.summaryOnly() {
		tasks = []Task{summaryTask(r)}
	} else if opts.listsKilled() {
		tasks = append(tasks, killedTasks(r)...)
	}
	for i := range tasks {
		line, err := MarshalCompact(&tasks[i])
		if err == nil {
			_, err = out.Write(append(line, '\n'))
		}
		if err != nil {
			return fmt.Errorf("write agent task: %w", err)
		}
	}
	if err := out.Flush(); err != nil {
		return fmt.Errorf("write agent task: %w", err)
	}
	return nil
}

func summaryTask(r *Report) Task {
	s := r.Summary
	why := fmt.Sprintf("%d of %d mutants killed, %d survived, %d findings", s.Killed, s.Mutants, s.Survived, s.Findings)
	evidence := fmt.Sprintf("mutation score %.1f%%", s.MutationScore*100)
	if s.Nondeterministic > 0 {
		evidence += "; " + nondeterministicNote(s.Nondeterministic) + "; make those tests deterministic with a fixed seed or a fake clock"
	}
	return Task{Kind: "summary", Why: why, Evidence: evidence}
}

func killedTasks(r *Report) []Task {
	var tasks []Task
	for _, m := range killedMutants(r) {
		tasks = append(tasks, Task{
			Kind: "killed-mutant", File: relURI(r.Root, m.File), Line: m.Line,
			Test: strings.Join(m.KilledBy, ", "), Function: m.Function,
			Why:      m.Function + " is killed by the tests named in test: a change to it is caught",
			Evidence: "status killed",
		})
	}
	return tasks
}

func agentTasks(r *Report) []Task {
	tasks := []Task{}
	if r.Mutation != nil {
		tasks = append(tasks, candidateTasks(r)...)
		tasks = append(tasks, mutantTasks(r)...)
	}
	return append(tasks, findingTasks(r)...)
}

func candidateTasks(r *Report) []Task {
	cands := slices.Clone(r.Mutation.Candidates)
	slices.SortStableFunc(cands, func(a, b DeletionCandidate) int { return int(b.WallMS - a.WallMS) })
	tasks := make([]Task, 0, len(cands))
	uri := candidateURIs(r)
	for _, c := range cands {
		gain := fmt.Sprintf("saves %d ms of test wall time per run", c.WallMS)
		tasks = append(tasks, Task{
			Kind:         "redundant-test",
			Rule:         RuleRedundantTest,
			File:         uri(c),
			Test:         c.Test,
			Why:          c.Reason,
			Prompt:       candidatePrompt(c),
			Evidence:     candidateEvidence(c),
			ExpectedGain: gain,
		})
	}
	return tasks
}

func candidatePrompt(c DeletionCandidate) string {
	if len(c.Subsumed) == 0 {
		return fmt.Sprintf("In package %s, test %s: %s. Delete it, then run the package tests. It costs %d ms per run.", c.Package, c.Test, c.Reason, c.WallMS)
	}
	return fmt.Sprintf("In package %s, test %s is subsumed by %s: %s. Delete it, or move any case only it covers into the subsuming test, then run the package tests. It costs %d ms per run.", c.Package, c.Test, strings.Join(c.Subsumed, ", "), c.Reason, c.WallMS)
}

func candidateEvidence(c DeletionCandidate) string {
	if len(c.Subsumed) == 0 {
		return fmt.Sprintf("kills %d mutants", c.Kills)
	}
	return fmt.Sprintf("kills %d mutants, all also killed by %s", c.Kills, strings.Join(c.Subsumed, ", "))
}

func mutantTasks(r *Report) []Task {
	var tasks []Task
	for i := range r.Mutation.Mutants {
		m := &r.Mutation.Mutants[i]
		if m.Status != Survived {
			continue
		}
		covering := coveredBy(m.Covering)
		why := fmt.Sprintf("%s runs under %s but replacing its body with a zero-value return changes no test result", m.Function, covering)
		prompt := fmt.Sprintf("In %s:%d, function %s is pseudo-tested: with its body removed the tests still pass. Add an assertion in %s, or a new test, that fails when %s returns the wrong result or skips its effect. Keep the test's runtime the same or lower.",
			relURI(r.Root, m.File), m.Line, m.Function, covering, m.Function)
		if m.Fix != nil && m.Fix.Prompt != "" {
			prompt = m.Fix.Prompt
		}
		tasks = append(tasks, Task{
			Kind: "pseudo-tested", Rule: RulePseudoTested, File: relURI(r.Root, m.File), Line: m.Line,
			Test: strings.Join(m.Covering, ", "), Function: m.Function, Why: why, Prompt: prompt,
			Evidence:     "status survived with the function body replaced by a zero-value return",
			ExpectedGain: "closes a blind spot: a regression in this function would reach production unnoticed",
		})
	}
	return tasks
}

func findingTasks(r *Report) []Task {
	sorted := slices.Clone(r.Findings)
	slices.SortStableFunc(sorted, func(a, b Finding) int { return severityRank(a.Severity) - severityRank(b.Severity) })
	tasks := make([]Task, 0, len(sorted))
	for _, f := range sorted {
		file := relURI(r.Root, f.File)
		why, prompt := f.Message, findingPrompt(file, f)
		if f.Fix != nil {
			if f.Fix.Explanation != "" {
				why = f.Fix.Explanation
			}
			if f.Fix.Prompt != "" {
				prompt = f.Fix.Prompt
			}
		}
		tasks = append(tasks, Task{
			Kind: "finding", Rule: f.Rule, File: file, Line: f.Line, Test: f.Test,
			Why: why, Prompt: prompt, Evidence: f.Evidence, ExpectedGain: findingGain(f.Severity),
		})
	}
	return tasks
}

func severityRank(s Severity) int {
	switch s {
	case Error:
		return 0
	case Warning:
		return 1
	}
	return 2
}

func findingGain(s Severity) string {
	if s == Error {
		return "restores a test that can fail, so regressions in the code it covers are caught"
	}
	return "removes CI time or flakiness the test adds"
}

func findingPrompt(file string, f Finding) string {
	where := fmt.Sprintf("In %s:%d", file, f.Line)
	if f.Test != "" {
		where += ", test " + f.Test
	}
	return fmt.Sprintf("%s: %s. %s. Keep the test's runtime the same or lower.", where, f.Message, f.Hint)
}
