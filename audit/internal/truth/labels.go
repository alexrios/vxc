// Package truth measures vxaudit against a corpus whose every smell and mutation verdict is labelled by hand.
// It scores precision and recall per smell rule and the confusion of mutation verdicts, and the gate fails on any regression.
package truth

import (
	"encoding/json"
	"fmt"
	"os"
)

// The verdict labels a function may carry; Equivalent is a mutant no test can legitimately kill.
const (
	Killed     = "killed"
	Survived   = "survived"
	NotCovered = "not_covered"
	Equivalent = "equivalent"
)

// TestLabel is the expected smells of one test or, with Helper set, of one non-test function of a test file.
type TestLabel struct {
	File   string   `json:"file"`
	Name   string   `json:"name"`
	Helper bool     `json:"helper,omitempty"`
	Rules  []string `json:"rules"`
	Note   string   `json:"note,omitempty"`
}

// FuncLabel is the expected verdict of the mutant of one function.
type FuncLabel struct {
	Package  string `json:"package"`
	Function string `json:"function"`
	Verdict  string `json:"verdict"`
	Note     string `json:"note,omitempty"`
}

// Labels is the ground truth of a corpus.
type Labels struct {
	Tests     []TestLabel `json:"tests"`
	Functions []FuncLabel `json:"functions"`
}

// LoadLabels reads and validates a labels file.
func LoadLabels(path string) (Labels, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Labels{}, fmt.Errorf("labels: %w", err)
	}
	var l Labels
	if err := json.Unmarshal(data, &l); err != nil {
		return Labels{}, fmt.Errorf("labels %s: %w", path, err)
	}
	for _, f := range l.Functions {
		switch f.Verdict {
		case Killed, Survived, NotCovered, Equivalent:
		default:
			return Labels{}, fmt.Errorf("labels %s: %s.%s has unknown verdict %q", path, f.Package, f.Function, f.Verdict)
		}
	}
	return l, nil
}
