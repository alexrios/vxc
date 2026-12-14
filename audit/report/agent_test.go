package report

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func readTasks(t *testing.T, r *Report) []Task {
	t.Helper()
	var buf bytes.Buffer
	if err := WriteAgent(&buf, r); err != nil {
		t.Fatalf("WriteAgent: %v", err)
	}
	var tasks []Task
	for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		if line == "" {
			continue
		}
		var task Task
		if err := json.Unmarshal([]byte(line), &task); err != nil {
			t.Fatalf("line %q: %v", line, err)
		}
		tasks = append(tasks, task)
	}
	return tasks
}

func TestWriteAgentOrdersByExpectedGain(t *testing.T) {
	r := &Report{
		Root: "/repo",
		Findings: []Finding{
			{Rule: "VXA003", Severity: Warning, File: "w_test.go", Line: 2, Test: "TestW", Message: "sleeps", Hint: "wait"},
			{Rule: "VXA001", Severity: Error, File: "e_test.go", Line: 1, Test: "TestE", Message: "no assertion", Hint: "assert"},
		},
		Mutation: &Mutation{
			Mutants: []Mutant{{Function: "F", File: "/repo/f.go", Line: 9, Status: Survived, Covering: []string{"TestF"}}},
			Candidates: []DeletionCandidate{
				{Package: "p", Test: "TestSmall", WallMS: 10, Reason: "r"},
				{Package: "p", Test: "TestBig", WallMS: 500, Reason: "r", Subsumed: []string{"TestX"}},
			},
		},
	}
	tasks := readTasks(t, r)
	var got []string
	for _, task := range tasks {
		got = append(got, task.Kind+":"+task.Rule)
	}
	want := "redundant-test:VXA101,redundant-test:VXA101,pseudo-tested:VXA100,finding:VXA001,finding:VXA003"
	if strings.Join(got, ",") != want {
		t.Errorf("order = %v, want %s", got, want)
	}
	if tasks[0].Test != "TestBig" {
		t.Errorf("first candidate = %s, want TestBig", tasks[0].Test)
	}
	if tasks[2].File != "f.go" || tasks[2].Function != "F" || tasks[2].Line != 9 {
		t.Errorf("pseudo-tested task = %+v", tasks[2])
	}
}

func TestWriteAgentBuildsPromptFromMessageAndHint(t *testing.T) {
	r := &Report{Findings: []Finding{{Rule: "VXA001", Severity: Error, File: "a_test.go", Line: 4, Test: "TestA", Message: "no assertion", Hint: "assert"}}}
	got := readTasks(t, r)[0].Prompt
	want := "In a_test.go:4, test TestA: no assertion. assert. Keep the test's runtime the same or lower."
	if got != want {
		t.Errorf("prompt = %q, want %q", got, want)
	}
}

func TestWriteAgentPrefersFixPrompt(t *testing.T) {
	r := &Report{Findings: []Finding{{Rule: "VXA001", Severity: Error, Message: "m", Fix: &Fix{Explanation: "why", Prompt: "do this"}}}}
	task := readTasks(t, r)[0]
	if task.Prompt != "do this" || task.Why != "why" {
		t.Errorf("task = %+v, want fix prompt and explanation", task)
	}
}

func TestWriteAgentEmitsNothingForCleanReport(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteAgent(&buf, &Report{}); err != nil || buf.Len() != 0 {
		t.Errorf("output = %q, err = %v, want empty", buf.String(), err)
	}
}
