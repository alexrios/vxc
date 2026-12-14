package mutate

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/engine"
	"github.com/versatile-sh/vxc/audit/report"
)

const standaloneVotes = 3

const (
	standaloneBallot       = 6
	standaloneConfident    = 10
	standaloneConfirm      = 20
	standaloneMaxBallots   = 60
	standaloneRefineExtra  = 20
	standaloneRefineLow    = 0.75
	standaloneRefineHigh   = 0.97
	standaloneSurviveLow   = 0.1
	standaloneSurviveHigh  = 0.3
	standaloneBallotBudget = 3 * time.Second
	standaloneKillRate     = 0.91
	standaloneSurviveRate  = 0.2
	skipFlagUnknown        = "flag provided but not defined: -test.skip"
)

const maxStandaloneJudged = 400

const timedOutBallot = "T"

const (
	voteLaneCap   = 4
	voteCoreShare = 0.25
	voteUtilFloor = 0.05
)

func (p *pkgRun) judgedStandalone(i int) bool {
	m := &p.mutants[i]
	switch m.Status {
	case report.Nondeterministic, report.Unstable, report.TimedOut:
		return true
	case report.Survived:
		return p.coveredByClock(i)
	case report.Killed:
		ids := p.killedBy[i]
		if len(ids) == 0 {
			return false
		}
		for _, id := range ids {
			if !p.mod.clockTest(id) {
				return false
			}
		}
		return true
	}
	return false
}

func (p *pkgRun) standaloneSupersedes() []bool {
	if !p.opts.VerifyStandalone || p.opts.Verdict != VerdictVotes || !p.tester || !p.hasTests {
		return make([]bool, len(p.mutants))
	}
	out := make([]bool, len(p.mutants))
	n := 0
	for i := range p.mutants {
		if !p.hit[i] && p.judgedStandalone(i) {
			out[i] = true
			n++
		}
	}
	if n == 0 || n > maxStandaloneJudged {
		return make([]bool, len(p.mutants))
	}
	return out
}

func (p *pkgRun) confirmStandalone(ctx context.Context) error {
	if !p.opts.VerifyStandalone || p.opts.Verdict != VerdictVotes || !p.tester || !p.hasTests {
		return nil
	}
	var idx []int
	for i := range p.mutants {
		if !p.hit[i] && !p.deferredOut(i) && p.judgedStandalone(i) {
			idx = append(idx, i)
		}
	}
	if len(idx) == 0 || len(idx) > maxStandaloneJudged {
		return nil
	}
	p.result.StandaloneJudged += len(idx)
	srcs, err := p.readSources()
	if err != nil {
		return nil
	}
	typed, err := p.typeCheck(srcs)
	if err != nil {
		return nil
	}
	binaries := make([]string, len(idx))
	type ballot struct {
		status report.Status
		found  []testID
		runs   int
		trail  string
	}
	ballots := make([]ballot, len(idx))
	vote := func(k int) {
		ballots[k].status, ballots[k].found, ballots[k].runs, ballots[k].trail = p.voteStandalone(ctx, binaries[k], p.mutants[idx[k]].Status, p.independentOf(idx[k]), p.mod.clockFunction(p.pkg.ImportPath, p.mutants[idx[k]].Function))
	}
	traceSpan("standalone-judge", func() {
		pipelineLanes(p.opts.Jobs, len(idx), voteLaneCap, p.allowedVoteLanes, func(k int) (string, bool) {
			binaries[k] = p.buildStandalone(ctx, k, typed, srcs, p.mutants[idx[k]])
			return binaries[k], p.mutants[idx[k]].Status == report.TimedOut
		}, vote)
	})
	for k, i := range idx {
		if ctx.Err() != nil {
			continue
		}
		if binaries[k] == "" {
			if err := p.confirmUnjudgedTimeout(ctx, i); err != nil {
				return err
			}
			continue
		}
		status, found, runs := ballots[k].status, ballots[k].found, ballots[k].runs
		p.traceBallot(i, status, found, ballots[k].trail)
		p.result.Executions += runs
		if status == "" && !strings.HasPrefix(ballots[k].trail, timedOutBallot) {
			if err := p.confirmUnjudgedTimeout(ctx, i); err != nil {
				return err
			}
		}
		if status == "" || status == p.mutants[i].Status {
			continue
		}
		if status != report.Nondeterministic {
			p.mutants[i].NondeterministicBy = nil
		}
		switch status {
		case report.Nondeterministic:
			p.mutants[i].NondeterministicBy = displayTests(p.pkg.ImportPath, sortedIDs(idSet(found)))
		case report.Killed:
			p.killedBy[i] = found
			p.mutants[i].KilledBy = displayTests(p.pkg.ImportPath, sortedIDs(idSet(found)))
		}
		p.reclassify(i, status)
	}
	return nil
}

func (p *pkgRun) buildStandalone(ctx context.Context, k int, typed *engine.Typed, srcs map[string][]byte, m report.Mutant) string {
	name := filepath.Base(m.File)
	mutated, err := realMutant(typed, p.opts.ops, name, srcs[name], m, false)
	if err != nil {
		return ""
	}
	dir := filepath.Join(p.tmp, "standalone", strconv.Itoa(k))
	dst := filepath.Join(dir, name)
	if engine.WriteFile(dst, mutated) != nil {
		return ""
	}
	bound := filepath.Join(dir, engine.StackBoundFileName)
	if engine.WriteFile(bound, engine.StackBoundSource(p.pkg.Name)) != nil {
		return ""
	}
	overlay, err := engine.WriteOverlay(filepath.Join(dir, "overlay.json"), map[string]string{
		filepath.Join(p.pkg.Dir, name):                      dst,
		filepath.Join(p.pkg.Dir, engine.StackBoundFileName): bound,
	})
	if err != nil {
		return ""
	}
	binary := filepath.Join(dir, engine.TestBinaryName(p.pkg.ImportPath))
	_, reason, err := goTestBuildNiced(ctx, p.pkg.Dir, childEnv(p.opts.Env), binary, p.opts.tagArgs("-overlay", overlay)...)
	if err != nil || reason != "" {
		return ""
	}
	return binary
}

func (p *pkgRun) voteStandalone(ctx context.Context, binary string, pre report.Status, skip []string, wide bool) (report.Status, []testID, int, string) {
	names := make([]string, len(p.infos))
	for i, in := range p.infos {
		names[i] = in.Name
	}
	var found []testID
	var tally ballotTally
	var spent time.Duration
	began := p.opts.Clock.Now()
	var trail strings.Builder
	partial := false
	vote := func() (cmdResult, bool) {
		stopEarly := found != nil || pre == report.Killed
		res := p.runVote(ctx, binary, stopEarly, skip)
		spent += res.Wall
		if res.Err == nil && res.TimedOut {
			trail.WriteString(timedOutBallot)
			return res, false
		}
		if res.Err != nil || res.TimedOut {
			trail.WriteString("E")
			return res, false
		}
		if res.Failed {
			trail.WriteString("K")
			if found == nil {
				found = killers(res.Out, stage{pkg: p, names: names}, false)
				partial = stopEarly
			}
			tally.killed++
		} else {
			trail.WriteString("S")
			tally.survived++
		}
		return res, true
	}
	first, ok := vote()
	if ok && len(skip) > 0 && first.Failed && bytes.Contains(first.Out, []byte(skipFlagUnknown)) {
		tally, found, skip, partial = ballotTally{}, nil, nil, false
		trail.Reset()
		first, ok = vote()
	}
	if !ok {
		return "", nil, tally.runs() + 1, trail.String()
	}
	var status report.Status
	if limit := ballotLimit(first.Wall); limit < standaloneBallot {
		for tally.runs() < standaloneVotes && tally.killed < 2 && tally.survived < 2 {
			if _, ok := vote(); !ok {
				return "", nil, tally.runs() + 1, trail.String()
			}
		}
		status = tally.legacy(pre)
	} else {
		for tally.runs() < limit {
			if tally.runs() >= tally.needed(pre, wide) && tally.unanimous() {
				break
			}
			if _, ok := vote(); !ok {
				return "", nil, tally.runs() + 1, trail.String()
			}
		}
		for refine := refineLimit(tally.runs(), first.Wall); tally.ambiguous(pre) && tally.runs() < refine; {
			if _, ok := vote(); !ok {
				return "", nil, tally.runs() + 1, trail.String()
			}
		}
		status = tally.verdict(pre)
	}
	if len(skip) > 0 {
		trail.WriteString("+skip" + strconv.Itoa(len(skip)))
	}
	trail.WriteString(fmt.Sprintf("@run%dms/lane%dms", spent.Milliseconds(), p.opts.Clock.Since(began).Milliseconds()))
	if partial && status != pre {
		if res := p.runVote(ctx, binary, false, skip); res.Failed && res.Err == nil && !res.TimedOut {
			found = killers(res.Out, stage{pkg: p, names: names}, false)
		}
	}
	return status, found, tally.runs(), trail.String()
}

func (p *pkgRun) allowedVoteLanes() int {
	wall := p.voteWall.Load()
	if wall <= 0 {
		return 1
	}
	util := max(float64(p.voteCPU.Load())/float64(wall), voteUtilFloor)
	return int(voteCoreShare * float64(cpuCount()) / util)
}

func (p *pkgRun) runVote(ctx context.Context, binary string, stopEarly bool, skip []string) cmdResult {
	args := []string{"-test.count=1"}
	if len(skip) > 0 {
		args = append(args, "-test.skip=^("+strings.Join(skip, "|")+")$")
	}
	if stopEarly {
		args = append(args, "-test.failfast")
	}
	res := runStackBoundBinary(ctx, p.pkg.Dir, childEnv(p.opts.Env), p.rebuildTimeout(), p.residentLimit(), binary, args...)
	p.voteCPU.Add(int64(res.CPU))
	p.voteWall.Add(int64(res.Wall))
	return res
}

func (p *pkgRun) traceBallot(i int, status report.Status, found []testID, trail string) {
	if !traceEnabled() {
		return
	}
	m := &p.mutants[i]
	traceNote(fmt.Sprintf("ballot %s:%d:%d:%s pre=%s post=%s trail=%s covering=%d killedby=%s found=%s", filepath.Base(m.File), m.Line, m.Column, m.Operator, m.Status, status, trail, len(p.covering[i]), joinIDs(p.killedBy[i]), joinIDs(found)))
}

func joinIDs(ids []testID) string {
	names := make([]string, len(ids))
	for k, id := range ids {
		names[k] = id.Name
	}
	return strings.Join(names, ",")
}

type ballotTally struct{ killed, survived int }

func (b ballotTally) runs() int { return b.killed + b.survived }

func (b ballotTally) unanimous() bool { return b.killed == 0 || b.survived == 0 }

func (b ballotTally) needed(prior report.Status, wide bool) int {
	if wide || (prior == report.Killed && b.killed == 0) || (prior == report.Survived && b.survived == 0) {
		return standaloneConfirm
	}
	return standaloneBallot
}

func (b ballotTally) ambiguous(prior report.Status) bool {
	n := b.runs()
	if n < standaloneMaxBallots {
		return false
	}
	kill := standaloneKillRate
	if prior == report.Killed {
		kill = standaloneRefineLow
	}
	lo, hi := wilson(b.killed, n)
	return (lo < kill && kill < hi) || (lo < standaloneSurviveRate && standaloneSurviveRate < hi)
}

func wilson(killed, n int) (float64, float64) {
	const z = 1.96
	p := float64(killed) / float64(n)
	nf := float64(n)
	centre := p + z*z/(2*nf)
	spread := z * math.Sqrt(p*(1-p)/nf+z*z/(4*nf*nf))
	denom := 1 + z*z/nf
	return (centre - spread) / denom, (centre + spread) / denom
}

func refineLimit(runs int, wall time.Duration) int {
	return runs + min(standaloneRefineExtra, int(4*standaloneBallotBudget/max(wall, time.Millisecond)))
}

func (b ballotTally) legacy(prior report.Status) report.Status {
	switch {
	case b.killed == b.runs():
		return report.Killed
	case b.survived == b.runs():
		return report.Survived
	case prior == report.Killed && b.killed >= b.survived:
		return report.Killed
	case prior == report.Survived && b.survived >= b.killed:
		return report.Survived
	}
	return report.Nondeterministic
}

func (b ballotTally) verdict(prior report.Status) report.Status {
	n := b.runs()
	switch {
	case b.survived == 0:
		return report.Killed
	case b.killed == 0:
		return report.Survived
	case n < standaloneConfident:
		return report.Nondeterministic
	}
	rate := float64(b.killed) / float64(n)
	switch {
	case rate >= standaloneKillRate || (prior == report.Killed && rate >= standaloneRefineLow):
		return report.Killed
	case rate <= standaloneSurviveRate:
		return report.Survived
	}
	return report.Nondeterministic
}

func ballotLimit(wall time.Duration) int {
	return min(standaloneMaxBallots, int(standaloneBallotBudget/max(wall, time.Millisecond)))
}

func (p *pkgRun) coveredByClock(i int) bool {
	for _, id := range p.covering[i] {
		if p.mod.clockTest(id) {
			return true
		}
	}
	return false
}

func (p *pkgRun) independentOf(i int) []string {
	m := p.mutants[i]
	if m.Status != report.Survived && m.Status != report.Killed {
		return nil
	}
	keep := map[string]bool{}
	for _, id := range p.covering[i] {
		keep[id.Name] = true
	}
	for _, id := range p.killedBy[i] {
		keep[id.Name] = true
	}
	if len(keep) == 0 {
		return nil
	}
	for _, id := range p.blind {
		keep[id.Name] = true
	}
	for _, in := range p.infos {
		id := testID{Pkg: p.pkg.ImportPath, Name: in.Name}
		if p.nondet[in.Name] || p.flakyTests[in.Name] || p.mod.unsafe[id] || p.mod.suspectTest(id) {
			keep[in.Name] = true
		}
	}
	names := make([]string, len(p.infos))
	for k, in := range p.infos {
		names[k] = in.Name
	}
	return p.mod.footprint().independentTests(p, m.File, m.Line, names, keep)
}

func (p *pkgRun) confirmUnjudgedTimeout(ctx context.Context, i int) error {
	if p.mutants[i].Status != report.TimedOut || p.holdVerify(i, nil) {
		return nil
	}
	return p.applyConfirmation(i, p.confirmVotes(ctx, i))
}
