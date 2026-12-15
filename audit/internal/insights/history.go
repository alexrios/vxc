// Package insights reads vxaudit runs over time: test health, a time budget and quarantine, all deterministic.
package insights

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/versatile-sh/vxc/audit/report"
)

// MaxRuns is how many runs the history store keeps; the oldest are dropped once it is full.
const MaxRuns = 200

// Outcome values of a test in one run.
const (
	Pass  = "pass"
	Fail  = "fail"
	Flaky = "flaky"
)

// Run is one line of the history store: one vxaudit run with the cost and verdict of each of its tests.
type Run struct {
	At     time.Time    `json:"at"`
	Commit string       `json:"commit,omitempty"`
	WallMS int64        `json:"wall_ms"`
	Tests  []TestRecord `json:"tests,omitempty"`
}

// TestRecord is one test in one run: its wall time, its outcome and how many mutants it killed.
type TestRecord struct {
	Package     string `json:"pkg"`
	Name        string `json:"name"`
	WallMS      int64  `json:"wall_ms"`
	Outcome     string `json:"outcome"`
	Kills       int    `json:"kills"`
	UniqueKills int    `json:"unique_kills"`
}

// NewRun builds the history line of rep: outcomes come from go test -json when given, otherwise a test of the mutation baseline passed.
func NewRun(rep *report.Report, at time.Time, commit string, outcomes map[Key]Counts) Run {
	run := Run{At: at, Commit: commit, WallMS: rep.Summary.WallMS}
	seen := map[Key]bool{}
	if rep.Mutation != nil {
		for _, t := range rep.Mutation.Tests {
			k := Key{t.Package, t.Name}
			seen[k] = true
			run.Tests = append(run.Tests, TestRecord{Package: t.Package, Name: t.Name, WallMS: t.WallMS, Outcome: outcomeOf(outcomes, k), Kills: t.Kills, UniqueKills: t.UniqueKills})
		}
	}
	for _, k := range sortedCountKeys(outcomes) {
		if !seen[k] {
			c := outcomes[k]
			run.Tests = append(run.Tests, TestRecord{Package: k.Package, Name: k.Name, WallMS: c.ElapsedMS, Outcome: c.Outcome()})
		}
	}
	return run
}

func outcomeOf(outcomes map[Key]Counts, k Key) string {
	if c, ok := outcomes[k]; ok {
		return c.Outcome()
	}
	return Pass
}

func sortedCountKeys(m map[Key]Counts) []Key {
	keys := make([]Key, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, compareKeys)
	return keys
}

// Append adds run to the store at path, rewriting it only when the cap of MaxRuns is reached.
func Append(path string, run Run) error {
	line, err := json.Marshal(run)
	if err != nil {
		return fmt.Errorf("encode run: %w", err)
	}
	stored := 0
	if err := eachLine(path, func([]byte) { stored++ }); err != nil {
		return err
	}
	if stored < MaxRuns {
		return appendLine(path, line)
	}
	return rewrite(path, stored-MaxRuns+1, line)
}

// Load reads every run of the store at path, oldest first; a missing store holds no runs.
func Load(path string) ([]Run, error) {
	runs := []Run{}
	var bad error
	if err := eachLine(path, func(line []byte) {
		if bad != nil {
			return
		}
		var r Run
		if err := json.Unmarshal(line, &r); err != nil {
			bad = fmt.Errorf("history %s line %d: %w", path, len(runs)+1, err)
			return
		}
		runs = append(runs, r)
	}); err != nil {
		return nil, err
	}
	if bad != nil {
		return nil, bad
	}
	return runs, nil
}

func eachLine(path string, visit func([]byte)) error {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("open history: %w", err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 16<<20)
	for sc.Scan() {
		if len(sc.Bytes()) > 0 {
			visit(sc.Bytes())
		}
	}
	if err := sc.Err(); err != nil {
		return fmt.Errorf("read history: %w", err)
	}
	return nil
}

func appendLine(path string, line []byte) (err error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create history dir: %w", err)
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("open history: %w", err)
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	_, err = f.Write(append(line, '\n'))
	return err
}

func rewrite(path string, drop int, last []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create history dir: %w", err)
	}
	tmp := path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return fmt.Errorf("create history: %w", err)
	}
	w := bufio.NewWriter(f)
	put := func(line []byte) {
		w.Write(line)
		w.WriteByte('\n')
	}
	err = eachLine(path, func(line []byte) {
		if drop--; drop < 0 {
			put(line)
		}
	})
	put(last)
	if err := errors.Join(err, w.Flush(), f.Close()); err != nil {
		return fmt.Errorf("write history: %w", err)
	}
	return os.Rename(tmp, path)
}
