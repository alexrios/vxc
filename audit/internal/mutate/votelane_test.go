package mutate

import (
	"path/filepath"

	"bytes"
	"github.com/versatile-sh/vxc/audit/internal/golist"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestPipelineVotesEveryBuiltItemOnceAndSkipsFailedBuilds(t *testing.T) {
	var mu sync.Mutex
	votes := map[int]int{}
	pipeline(4, 20, func(k int) (string, bool) {
		if k%5 == 0 {
			return "", false
		}
		return "bin", k%7 == 0
	}, func(k int) {
		mu.Lock()
		votes[k]++
		mu.Unlock()
	})
	for k := range 20 {
		want := 1
		if k%5 == 0 {
			want = 0
		}
		if votes[k] != want {
			t.Errorf("item %d voted %d times, want %d", k, votes[k], want)
		}
	}
}

func TestPipelineStartsVotingBeforeTheLastBuildFinishes(t *testing.T) {
	firstVote := make(chan struct{})
	var once sync.Once
	var overlapped atomic.Bool
	pipeline(4, 8, func(k int) (string, bool) {
		if k == 7 {
			select {
			case <-firstVote:
				overlapped.Store(true)
			case <-time.After(5 * time.Second):
			}
		}
		return "bin", false
	}, func(int) {
		once.Do(func() { close(firstVote) })
	})
	if !overlapped.Load() {
		t.Fatal("no vote ran while the last build was still going: votes wait for every build")
	}
}

func TestPipelineWithoutAGateKeepsOneVoteAtATimeAndBuildsOffTheVoteLane(t *testing.T) {
	var votes, builds, peakVotes, peakBuilds atomic.Int32
	bump := func(cur, peak *atomic.Int32) {
		n := cur.Add(1)
		for {
			p := peak.Load()
			if n <= p || peak.CompareAndSwap(p, n) {
				return
			}
		}
	}
	pipeline(4, 16, func(int) (string, bool) {
		bump(&builds, &peakBuilds)
		time.Sleep(3 * time.Millisecond)
		builds.Add(-1)
		return "bin", false
	}, func(int) {
		bump(&votes, &peakVotes)
		time.Sleep(5 * time.Millisecond)
		votes.Add(-1)
	})
	if peakVotes.Load() != 1 {
		t.Fatalf("%d votes ran at once, the vote lane is one", peakVotes.Load())
	}
	if peakBuilds.Load() > 3 {
		t.Fatalf("%d builds ran at once, jobs minus the vote lane is 3", peakBuilds.Load())
	}
}

func TestPipelineWithOneJobBuildsThenVotesInOrder(t *testing.T) {
	var order []string
	pipeline(1, 3, func(k int) (string, bool) {
		order = append(order, "b"+string(rune('0'+k)))
		return "bin", false
	}, func(k int) { order = append(order, "v"+string(rune('0'+k))) })
	if got := strings.Join(order, " "); got != "b0 v0 b1 v1 b2 v2" {
		t.Fatalf("order = %s", got)
	}
}

func TestLowPriorityWrapsTheCommandInNiceWhereAvailable(t *testing.T) {
	name, args := lowPriority("go", []string{"test", "-c"})
	if runtime.GOOS == "windows" {
		if name != "go" {
			t.Fatalf("name = %s", name)
		}
		return
	}
	if name != "nice" && name != "go" {
		t.Fatalf("name = %s, want the bare command", name)
	}
	if name != "go" && strings.Join(args, " ") != "-n 19 go test -c" {
		t.Fatalf("args = %v", args)
	}
}

func TestTimelineReportsWallBelowFourBusyLanes(t *testing.T) {
	t0 := time.Unix(100, 0)
	at := func(s, e int) (time.Time, time.Time) {
		return t0.Add(time.Duration(s) * time.Second), t0.Add(time.Duration(e) * time.Second)
	}
	var recs []traceRecord
	s, e := at(0, 10)
	recs = append(recs, traceRecord{phase: "confirm-standalone", start: s, end: e, span: true})
	for range 4 {
		s, e = at(0, 4)
		recs = append(recs, traceRecord{phase: "standalone-build", start: s, end: e})
	}
	s, e = at(4, 10)
	recs = append(recs, traceRecord{phase: "standalone-vote", start: s, end: e})
	tracer.began = t0
	var buf bytes.Buffer
	writeTimeline(&buf, recs)
	out := buf.String()
	if !strings.Contains(out, "trace-timeline: confirm-standalone 0 10000 2.20 6000 0") {
		t.Fatalf("timeline = %q", out)
	}
	if !strings.Contains(out, "trace-timeline: standalone-vote 4000 10000 procs=1") {
		t.Fatalf("timeline = %q", out)
	}
}

func TestPhaseOfSeparatesStandaloneBuildsAndVotes(t *testing.T) {
	if got := phaseOf("nice", []string{"-n", "19", "go", "test", "-c", "-overlay", "/t/standalone/3/overlay.json"}, nil); got != "standalone-build" {
		t.Errorf("build = %s", got)
	}
	if got := phaseOf("/t/standalone/3/a.test", []string{"-test.count=1"}, nil); got != "standalone-vote" {
		t.Errorf("vote = %s", got)
	}
}

func TestClassifyUnsafeReleasesOnlyTheTestsThatFailJustWhenRepeated(t *testing.T) {
	unsafe, released := classifyUnsafe(
		[]string{"TestPort", "TestRepeat", "TestRepeatAndPort", "TestShared"},
		[]string{"TestRepeat", "TestRepeatAndPort"},
		[]string{"TestRepeatAndPort"},
	)
	if got := strings.Join(unsafe, " "); got != "TestPort TestRepeatAndPort TestShared" {
		t.Errorf("unsafe = %s", got)
	}
	if got := strings.Join(released, " "); got != "TestRepeat" {
		t.Errorf("released = %s", got)
	}
}

func TestATestThatFailsOnlyWhenRepeatedInOneProcessStaysOnTheParallelLanes(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	t.Setenv("GOWORK", "off")
	root, err := filepath.Abs("testdata/repeat")
	if err != nil {
		t.Fatal(err)
	}
	pkgs, err := golist.Load(t.Context(), root, []string{"."})
	if err != nil {
		t.Fatal(err)
	}
	EnableTrace(time.Now)
	res, err := Run(t.Context(), Options{Root: root, Jobs: 4, Selection: "cover", Operators: "all"}, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	WriteTrace(&buf)
	if !strings.Contains(buf.String(), "probe: 0 of 2 tests unsafe, 1 released") {
		t.Fatalf("probe note missing: %s", buf.String())
	}
	for _, m := range res.Mutants {
		if m.Status == "" {
			t.Errorf("mutant %s has no verdict", m.Key)
		}
	}
}

func TestPipelineKeepsBuildingWhileInlineVotesWait(t *testing.T) {
	var built atomic.Int32
	allBuilt := make(chan struct{})
	var voted, starved atomic.Int32
	done := make(chan struct{})
	go func() {
		defer close(done)
		pipeline(4, 9, func(k int) (string, bool) {
			if built.Add(1) == 9 {
				close(allBuilt)
			}
			return "bin", k < 3
		}, func(k int) {
			if k < 3 {
				select {
				case <-allBuilt:
				case <-time.After(2 * time.Second):
					starved.Add(1)
				}
			}
			voted.Add(1)
		})
	}()
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		t.Fatal("pipeline did not finish")
	}
	if got := voted.Load(); got != 9 {
		t.Fatalf("%d of 9 votes ran", got)
	}
	if starved.Load() != 0 {
		t.Fatal("inline votes held the build lanes: the builds did not finish while they waited")
	}
}

func peakVotesOf(lanes int, allowed func() int, items int) int32 {
	var cur, peak atomic.Int32
	pipelineLanes(8, items, lanes, allowed, func(int) (string, bool) { return "bin", false }, func(int) {
		n := cur.Add(1)
		for {
			p := peak.Load()
			if n <= p || peak.CompareAndSwap(p, n) {
				break
			}
		}
		time.Sleep(10 * time.Millisecond)
		cur.Add(-1)
	})
	return peak.Load()
}

func TestPipelineLanesNeverRunMoreVotesThanTheGateAllows(t *testing.T) {
	if got := peakVotesOf(4, func() int { return 1 }, 24); got != 1 {
		t.Fatalf("gate of 1 let %d votes run at once", got)
	}
	if got := peakVotesOf(4, func() int { return 3 }, 24); got != 3 {
		t.Fatalf("gate of 3 let %d votes run at once", got)
	}
	if got := peakVotesOf(2, func() int { return 8 }, 24); got != 2 {
		t.Fatalf("2 lanes let %d votes run at once", got)
	}
}

func TestVoteLanesFollowTheMeasuredCPUShareOfTheVotes(t *testing.T) {
	old := cpuCount
	cpuCount = func() int { return 8 }
	t.Cleanup(func() { cpuCount = old })
	var p pkgRun
	if got := p.allowedVoteLanes(); got != 1 {
		t.Fatalf("before any vote: %d lanes", got)
	}
	p.voteCPU.Store(int64(500 * time.Millisecond))
	p.voteWall.Store(int64(time.Second))
	if got := p.allowedVoteLanes(); got != 4 {
		t.Fatalf("half a core per vote on 8 cores: %d lanes", got)
	}
	p.voteCPU.Store(int64(4 * time.Second))
	if got := p.allowedVoteLanes(); got != 0 && got != 1 {
		t.Fatalf("four cores per vote: %d lanes", got)
	}
}
