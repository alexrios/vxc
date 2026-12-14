package report

import (
	"fmt"
	"strings"
)

// TestRun is the test step of one CI pass: what the diff selected, how long each stage took and every test that ran.
type TestRun struct {
	Mode     string `json:"mode"`
	Reason   string `json:"reason"`
	Base     string `json:"base"`
	Selected int    `json:"selected_tests,omitempty"`
	Total    int    `json:"total_tests,omitempty"`
	Reused   int    `json:"binaries_reused"`
	Built    int    `json:"binaries_built"`
	PlanMS   int64  `json:"plan_ms"`
	BuildMS  int64  `json:"build_ms"`
	RunMS    int64  `json:"run_ms"`
	VetMS    int64  `json:"vet_ms"`
	ReportMS int64  `json:"report_ms"`
	WallMS   int64  `json:"wall_ms"`

	Runner       string `json:"runner,omitempty"`
	RunnerReason string `json:"runner_reason,omitempty"`

	Packages []TestPackage `json:"packages"`
}

// TestPackage is one package binary run: its tests, wall and CPU time and, when it failed, the tail of its output.
type TestPackage struct {
	Path       string     `json:"path"`
	WallMS     int64      `json:"wall_ms"`
	CPUMS      int64      `json:"cpu_ms"`
	Failed     bool       `json:"failed"`
	BuildErr   string     `json:"build_error,omitempty"`
	Output     string     `json:"output,omitempty"`
	FlakyCause string     `json:"flaky_cause,omitempty"`
	Tests      []TestCase `json:"tests"`
}

// TestCase is one top-level test; a flaky test failed first and passed on a retry.
type TestCase struct {
	Name     string  `json:"name"`
	Status   string  `json:"status"`
	Seconds  float64 `json:"seconds"`
	Attempts int     `json:"attempts"`
}

// Counts returns how many tests ran, failed and were flaky.
func (t *TestRun) Counts() (ran, failed, flaky int) {
	for _, p := range t.Packages {
		for _, c := range p.Tests {
			ran++
			switch c.Status {
			case "fail":
				failed++
			case "flaky":
				flaky++
			}
		}
	}
	return ran, failed, flaky
}

func (t *TestRun) line() string {
	ran, failed, flaky := t.Counts()
	return fmt.Sprintf("%s: %d tests in %d packages, %d failed, %d flaky; plan %dms, build %dms, run %dms, vet %dms, report %dms", t.Mode, ran, len(t.Packages), failed, flaky, t.PlanMS, t.BuildMS, t.RunMS, t.VetMS, t.ReportMS)
}

func mdTestRun(b *strings.Builder, r *Report) {
	if r.Run == nil {
		return
	}
	b.WriteString("## Tests\n\n" + r.Run.line() + "\n\n" + r.Run.Reason + "\n\n")
}

func prettyTestRun(r *Report) []string {
	if r.Run == nil {
		return nil
	}
	return []string{"Tests  " + r.Run.line(), "  " + r.Run.Reason}
}
