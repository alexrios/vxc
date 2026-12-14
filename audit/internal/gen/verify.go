package gen

import (
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/engine"
	"github.com/versatile-sh/vxc/audit/internal/golist"
)

const (
	originalRuns  = 5
	rerunCount    = 5
	verifyTimeout = 120 * time.Second
)

var failedLine = regexp.MustCompile(`(?m)^\s*(--- FAIL:.*|panic:.*|\S+\.go:\d+:.*)`)

// Verdict is the outcome of verifying one candidate test against one mutant.
type Verdict struct {
	Accepted bool   `json:"accepted"`
	Reason   string `json:"reason"`
}

// Candidate is a test file proposed to kill mutants: Name is its file name inside the package directory.
type Candidate struct {
	Name    string
	Content []byte
}

// Verify accepts the candidate for a mutant only if it compiles, passes on the original five times, fails on the mutant
// and still passes on the original under -count=5 -shuffle=on. The verdicts are keyed by mutant ID.
func Verify(ctx context.Context, pkg golist.Package, tags string, cand Candidate, targets []Target) (map[int]Verdict, error) {
	tmp, err := os.MkdirTemp("", "vxaudit-verify-")
	if err != nil {
		return nil, fmt.Errorf("temp dir: %w", err)
	}
	defer os.RemoveAll(tmp)
	refuse := func(reason string) map[int]Verdict {
		out := map[int]Verdict{}
		for _, t := range targets {
			out[t.ID] = Verdict{Reason: reason}
		}
		return out
	}
	names, err := testNames(cand)
	if err != nil {
		return refuse(err.Error()), nil
	}
	binary, err := schemata{pkg: pkg, tmp: tmp, tags: tags, targets: targets, extra: map[string][]byte{cand.Name: cand.Content}}.build(ctx)
	var bad *BuildError
	if errors.As(err, &bad) {
		return refuse("does not compile: " + bad.Reason), nil
	}
	if err != nil {
		return nil, err
	}
	run := runner{ctx: ctx, binary: binary, dir: pkg.Dir, pattern: "^(" + strings.Join(names, "|") + ")$"}
	if reason, err := run.original(originalRuns, "-test.count=1"); err != nil || reason != "" {
		return refuse(reason), err
	}
	out := map[int]Verdict{}
	for _, t := range targets {
		out[t.ID], err = run.mutant(t.ID)
		if err != nil {
			return nil, err
		}
	}
	reason, err := run.original(1, "-test.count="+strconv.Itoa(rerunCount), "-test.shuffle=on")
	if err != nil || reason != "" {
		return refuse("flaky: " + reason), err
	}
	return out, nil
}

func testNames(c Candidate) ([]string, error) {
	if !strings.HasSuffix(c.Name, "_test.go") || filepath.Base(c.Name) != c.Name {
		return nil, fmt.Errorf("test file name %q must be a plain name ending in _test.go", c.Name)
	}
	file, err := parser.ParseFile(token.NewFileSet(), c.Name, c.Content, 0)
	if err != nil {
		return nil, fmt.Errorf("does not compile: %v", err)
	}
	var names []string
	for _, d := range file.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok && fn.Recv == nil && strings.HasPrefix(fn.Name.Name, "Test") && len(fn.Name.Name) > 4 {
			names = append(names, regexp.QuoteMeta(fn.Name.Name))
		}
	}
	if len(names) == 0 {
		return nil, errors.New("the file declares no Test function")
	}
	return names, nil
}

type runner struct {
	ctx     context.Context
	binary  string
	dir     string
	pattern string
}

func (r runner) exec(mutant int, extra ...string) (cmdResult, error) {
	args := append([]string{"-test.run", r.pattern}, extra...)
	return runCmd(r.ctx, r.dir, []string{"VXAUDIT_MUTANT=" + strconv.Itoa(mutant)}, verifyTimeout, r.binary, args...)
}

func (r runner) original(times int, extra ...string) (string, error) {
	for range times {
		res, err := r.exec(0, extra...)
		if err != nil {
			return "", err
		}
		switch {
		case res.TimedOut:
			return "timed out on the original", nil
		case res.Failed:
			return "fails on the original: " + failureLine(res.Out), nil
		case strings.Contains(string(res.Out), "no tests to run"):
			return "no test ran", nil
		}
	}
	return "", nil
}

func (r runner) mutant(id int) (Verdict, error) {
	res, err := r.exec(id, "-test.count=1")
	switch {
	case err != nil:
		return Verdict{}, err
	case res.TimedOut:
		return Verdict{Reason: "timed out on the mutant"}, nil
	case !res.Failed:
		return Verdict{Reason: "does not kill the mutant: passes on it"}, nil
	}
	return Verdict{Accepted: true, Reason: "passes on the original 5 times, fails on the mutant, passes 5 shuffled reruns: " + failureLine(res.Out)}, nil
}

func failureLine(out []byte) string {
	if m := failedLine.FindSubmatch(out); m != nil {
		return strings.TrimSpace(string(m[1]))
	}
	return strings.TrimSpace(engine.FirstErrorLine(out))
}
