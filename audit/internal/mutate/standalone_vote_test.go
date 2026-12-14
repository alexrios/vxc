package mutate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/audit/internal/golist"
	"github.com/versatile-sh/vxc/audit/report"
)

func scriptedVoter(t *testing.T, outcomes string) (*pkgRun, string, func() []string) {
	t.Helper()
	dir := t.TempDir()
	log := filepath.Join(dir, "args.log")
	seq := filepath.Join(dir, "seq")
	script := "#!/bin/sh\nsleep 0.65\necho \"$*\" >>" + log + "\nn=$(cat " + seq + " 2>/dev/null || echo 0)\nn=$((n+1))\necho $n >" + seq + "\n" +
		"o=$(echo " + outcomes + " | cut -c$n)\n" +
		"if [ \"$o\" = K ]; then\n\techo '--- FAIL: TestA'\n\tif [ \"$*\" = '-test.count=1' ]; then echo '--- FAIL: TestB'; fi\n\texit 1\nfi\nexit 0\n"
	bin := filepath.Join(dir, "vote.test")
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	p := &pkgRun{pkg: golist.Package{ImportPath: "example.com/demo", Dir: dir}, infos: []testInfo{{Name: "TestA"}, {Name: "TestB"}}}
	return p, bin, func() []string {
		b, _ := os.ReadFile(log)
		return strings.Fields(strings.ReplaceAll(strings.TrimSpace(string(b)), "\n", " ;"))
	}
}

func TestAVoteStopsAtTheFirstFailureOnlyWhenNothingDependsOnTheFullFailureList(t *testing.T) {
	cases := []struct {
		name     string
		pre      report.Status
		outcomes string
		status   report.Status
		runs     int
		found    int
		failfast int
	}{
		{"killed stays killed", report.Killed, "KK", report.Killed, 2, 1, 2},
		{"survivor killed lists every failure once", report.Survived, "KK", report.Killed, 2, 2, 1},
		{"survivor stays survivor", report.Survived, "SS", report.Survived, 2, 0, 0},
		{"killed turns survivor", report.Killed, "SS", report.Survived, 2, 0, 2},
		{"killed split is decided by the main run", report.Killed, "KSKK", report.Killed, 3, 1, 3},
	}
	for _, c := range cases {
		eachSandbox(t, func(t *testing.T) {
			p, bin, args := scriptedVoter(t, c.outcomes)
			status, found, runs, _ := p.voteStandalone(t.Context(), bin, c.pre, nil, false)
			if status != c.status || runs != c.runs || len(found) != c.found {
				t.Fatalf("%s: status=%s runs=%d found=%d, want %s %d %d", c.name, status, runs, len(found), c.status, c.runs, c.found)
			}
			got := strings.Count(strings.Join(args(), " "), "-test.failfast")
			if got != c.failfast {
				t.Fatalf("%s: %d failfast runs, want %d (%v)", c.name, got, c.failfast, args())
			}
		})
	}
}

func TestAVoteSkipsOnlyTheTestsItWasGiven(t *testing.T) {
	eachSandbox(t, func(t *testing.T) {
		p, bin, args := scriptedVoter(t, "SS")
		p.voteStandalone(t.Context(), bin, report.Survived, []string{"TestB", "TestC"}, false)
		if got := strings.Count(strings.Join(args(), " "), "-test.skip=^(TestB|TestC)$"); got != 2 {
			t.Fatalf("%d runs carried the skip pattern, want 2 (%v)", got, args())
		}
		p, bin, args = scriptedVoter(t, "SS")
		p.voteStandalone(t.Context(), bin, report.Survived, nil, false)
		if strings.Contains(strings.Join(args(), " "), "-test.skip") {
			t.Fatalf("a vote with nothing to skip passed -test.skip: %v", args())
		}
	})
}
