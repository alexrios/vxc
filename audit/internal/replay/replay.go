// Package replay scores vxaudit against real fixes: each fix's own new tests are its witnesses, and the prune, select and flagged predictions are checked at that fix's commit.
package replay

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

// Defaults of the replay options, used when an option is left at its zero value.
const (
	DefaultOperators  = "extreme"
	DefaultJobs       = 1
	DefaultMaxBugs    = 20
	DefaultBugTimeout = 15 * time.Minute
	DefaultPinHistory = 1000
)

// Options is one replay: the repository, how many fix commits to scan, how many witnessed bugs to check and how each one is run.
type Options struct {
	Repo       string
	Commits    int
	MaxBugs    int
	Jobs       int
	Operators  string
	BugTimeout time.Duration
	PinHistory int
	Log        io.Writer
}

// Result is one replay: the bugs with their checks, the discarded fixes and the totals.
type Result struct {
	Tool      string    `json:"tool"`
	Version   int       `json:"version"`
	Repo      string    `json:"repo"`
	Examined  int       `json:"commits_examined"`
	Bugs      []Bug     `json:"bugs"`
	Discarded []Discard `json:"discarded"`
	Totals    Totals    `json:"totals"`
}

// Run checks the last opts.Commits fixes of opts.Repo, each at its own commit, and returns the checks of every fix that has a witness.
func Run(ctx context.Context, opts Options) (Result, error) {
	opts = opts.withDefaults()
	if err := opts.validate(); err != nil {
		return Result{}, err
	}
	r, err := openRepo(ctx, opts.Repo)
	if err != nil {
		return Result{}, err
	}
	cands, err := listCandidates(ctx, r, opts.Commits)
	if err != nil {
		return Result{}, err
	}
	tmp, err := os.MkdirTemp("", "vxaudit-replay-")
	if err != nil {
		return Result{}, fmt.Errorf("temp dir: %w", err)
	}
	defer os.RemoveAll(tmp)
	s := session{opts: opts, tmp: tmp}
	res := Result{Tool: "vxaudit replay", Version: 2, Repo: r.top, Bugs: []Bug{}, Discarded: []Discard{}}
	for _, c := range cands {
		if len(res.Bugs) == opts.MaxBugs {
			break
		}
		res.Examined++
		bug, reason, err := evaluateBounded(ctx, r, c, s)
		if err != nil {
			return Result{}, err
		}
		if bug == nil {
			res.Discarded = append(res.Discarded, Discard{Commit: c.SHA, Subject: c.Subject, Reason: reason})
			progress(opts.Log, c, "discarded: "+reason)
			continue
		}
		res.Bugs = append(res.Bugs, *bug)
		progress(opts.Log, c, "witnessed: "+bugLine(*bug))
	}
	res.Totals = totals(res.Bugs)
	return res, nil
}

func (o Options) withDefaults() Options {
	if o.Operators == "" {
		o.Operators = DefaultOperators
	}
	if o.Jobs == 0 {
		o.Jobs = DefaultJobs
	}
	if o.MaxBugs == 0 {
		o.MaxBugs = DefaultMaxBugs
	}
	if o.BugTimeout == 0 {
		o.BugTimeout = DefaultBugTimeout
	}
	if o.PinHistory == 0 {
		o.PinHistory = DefaultPinHistory
	}
	if o.Log == nil {
		o.Log = io.Discard
	}
	return o
}

func (o Options) validate() error {
	switch {
	case o.Commits < 1:
		return errors.New("commits must be at least 1")
	case o.MaxBugs < 1:
		return errors.New("max bugs must be at least 1")
	case o.Jobs < 1:
		return errors.New("jobs must be at least 1")
	case o.BugTimeout <= 0:
		return errors.New("bug timeout must be positive")
	}
	return nil
}

func evaluateBounded(ctx context.Context, r repo, c candidate, s session) (*Bug, string, error) {
	bctx, cancel := context.WithTimeout(ctx, s.opts.BugTimeout)
	defer cancel()
	bug, reason, err := evaluate(bctx, r, c, s)
	switch {
	case ctx.Err() != nil:
		return nil, "", fmt.Errorf("replay %s: %w", c.SHA, ctx.Err())
	case err != nil && bctx.Err() != nil:
		return nil, fmt.Sprintf("timeout after %s", s.opts.BugTimeout), nil
	case err != nil:
		return nil, "error: " + firstLine(err.Error()), nil
	}
	return bug, reason, nil
}

func progress(w io.Writer, c candidate, msg string) {
	fmt.Fprintf(w, "replay %s %s: %s\n", c.SHA[:12], c.Subject, msg)
}

func bugLine(b Bug) string {
	return fmt.Sprintf("prune=%s select=%s flagged=%s", pruneVerdict(b), verdict(b.SelectSafe, "safe", "false negative"), verdict(b.Flagged, "yes", "no"))
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}
