package compat

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func realMutesting(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "mutesting", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

var (
	resultLine = regexp.MustCompile(`^(PASS|FAIL|SKIP) "[^"]+" with checksum [0-9a-f]{32}$`)
	scoreLine  = regexp.MustCompile(`^The mutation score is \d+\.\d{6} \(\d+ passed, \d+ failed, \d+ duplicated, \d+ skipped, total is \d+\)$`)
)

func consoleShape(t *testing.T, out string) []string {
	t.Helper()
	var shape []string
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	for i := 0; i < len(lines); i++ {
		switch l := lines[i]; {
		case resultLine.MatchString(l):
			shape = append(shape, strings.Fields(l)[0])
			if i+1 >= len(lines) || lines[i+1] != frameLine {
				t.Fatalf("result line %q is not followed by the 150-dash frame", l)
			}
			i++
		case scoreLine.MatchString(l):
			shape = append(shape, "score")
		case l == "--- Original":
			shape = append(shape, "diff")
			for i+1 < len(lines) && !resultLine.MatchString(lines[i+1]) {
				i++
			}
		default:
			t.Fatalf("unexpected console line %q", l)
		}
	}
	return shape
}

func shapeKinds(shape []string) string {
	return strings.Join(shape, ",")
}

func TestMutestingConsoleKeepsThePeersLayout(t *testing.T) {
	real := consoleShape(t, string(realMutesting(t, "gm_plain.out")))
	for i, kind := range real {
		if kind == "FAIL" && (i == 0 || real[i-1] != "diff") {
			t.Fatalf("the peer prints the diff before a FAIL line, shape %s", shapeKinds(real))
		}
	}
	run := goldenRun(t)
	t.Chdir(t.TempDir())
	var stdout, stderr bytes.Buffer
	if code := (Mutesting{}).WriteMutesting(&stdout, &stderr, run); code != 0 {
		t.Fatalf("exit = %d, stderr %s", code, stderr.String())
	}
	mine := consoleShape(t, stdout.String())
	for i, kind := range mine {
		if kind == "FAIL" && (i == 0 || mine[i-1] != "diff") {
			t.Fatalf("diff does not precede FAIL, shape %s", shapeKinds(mine))
		}
	}
	if mine[len(mine)-1] != "score" || real[len(real)-1] != "score" {
		t.Fatalf("both end with the score line: mine %s, peer %s", shapeKinds(mine), shapeKinds(real))
	}
}

func TestMutestingReportMatchesThePeerSchema(t *testing.T) {
	var peer, mine mutestingReport
	peerRaw := realMutesting(t, "report.json")
	strictDecode(t, peerRaw, &peer)
	run := goldenRun(t)
	t.Chdir(t.TempDir())
	var stdout, stderr bytes.Buffer
	(Mutesting{}).WriteMutesting(&stdout, &stderr, run)
	raw, err := os.ReadFile("report.json")
	if err != nil {
		t.Fatal(err)
	}
	strictDecode(t, raw, &mine)
	keys := func(raw []byte) string {
		var doc map[string]json.RawMessage
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		var ks []string
		for k := range doc {
			ks = append(ks, k)
		}
		slices.Sort(ks)
		return strings.Join(ks, ",")
	}
	if keys(raw) != keys(peerRaw) {
		t.Fatalf("top-level keys differ: mine %s, peer %s", keys(raw), keys(peerRaw))
	}
	if peer.Stats.TotalMutantsCount != peer.Stats.KilledCount+peer.Stats.EscapedCount+peer.Stats.ErrorCount+peer.Stats.SkippedCount {
		t.Fatalf("the peer's total is not killed+escaped+errored+skipped: %+v", peer.Stats)
	}
	if want := float64(peer.Stats.KilledCount+peer.Stats.ErrorCount+peer.Stats.SkippedCount) / float64(peer.Stats.TotalMutantsCount); peer.Stats.Msi != want {
		t.Fatalf("peer msi %v, formula %v", peer.Stats.Msi, want)
	}
}

func TestMutestingListFilesPrintsOneFilePerLine(t *testing.T) {
	got := string(realMutesting(t, "gm_files.out"))
	if got != "calc.go\nextra.go\n" {
		t.Fatalf("peer --list-files = %q", got)
	}
}

func TestMutestingChecksumsEqualThePeersForTheSameMutation(t *testing.T) {
	var rep mutestingReport
	if err := json.Unmarshal(realMutesting(t, "report.json"), &rep); err != nil {
		t.Fatal(err)
	}
	sum := regexp.MustCompile(`checksum ([0-9a-f]{32})`)
	n := 0
	for _, m := range append(append([]mutestingMutant{}, rep.Killed...), rep.Escaped...) {
		want := sum.FindStringSubmatch(m.ProcessOutput)[1]
		if got := printedChecksum(m.Mutator.OriginalFilePath, m.Mutator.MutatedSourceCode); got != want {
			t.Errorf("checksum of %s mutation = %s, peer prints %s", m.Mutator.MutatorName, got, want)
		}
		n++
	}
	if n == 0 {
		t.Fatal("no mutation in the peer's report")
	}
}

func TestMutestingBlacklistSkipsAKnownMutationAndCountsItDuplicated(t *testing.T) {
	run, again := goldenRun(t), goldenRun(t)
	t.Chdir(t.TempDir())
	var stdout, stderr bytes.Buffer
	(Mutesting{}).WriteMutesting(&stdout, &stderr, run)
	first := regexp.MustCompile(`checksum ([0-9a-f]{32})`).FindStringSubmatch(stdout.String())[1]
	if err := os.WriteFile("black.txt", []byte(first+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	(Mutesting{Blacklist: []string{"black.txt"}}).WriteMutesting(&stdout, &stderr, again)
	if strings.Contains(stdout.String(), first) || !strings.Contains(stdout.String(), "1 duplicated") {
		t.Fatalf("blacklisted checksum still reported:\n%s", stdout.String())
	}
}

func TestMutestingExecProtocolMapsExitCodesToVerdicts(t *testing.T) {
	for code, want := range map[string]string{"0": "PASS", "1": "FAIL", "2": "SKIP", "5": "UNKOWN"} {
		t.Run(code, func(t *testing.T) { execVerdict(t, code, want) })
	}
}

func execVerdict(t *testing.T, code, want string) {
	{
		run := goldenRun(t)
		dir := t.TempDir()
		script := filepath.Join(dir, "exec.sh")
		body := "#!/bin/sh\ntest -n \"$MUTATE_CHANGED\" && test -f \"$MUTATE_CHANGED\" && test -n \"$MUTATE_ORIGINAL\" || exit 9\nexit " + code + "\n"
		if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Chdir(dir)
		var stdout, stderr bytes.Buffer
		(Mutesting{Exec: script, ExecTimeout: 10}).WriteMutesting(&stdout, &stderr, run)
		if !strings.HasPrefix(stdout.String(), want) && !strings.Contains(stdout.String(), "\n"+want+" ") {
			t.Errorf("exit %s: want %s lines, got\n%s", code, want, stdout.String())
		}
	}
}

func TestMutestingListNamesTheFifteenMutatorsOfThePeer(t *testing.T) {
	want := strings.Fields(string(realMutesting(t, "gm_list.out")))
	if strings.Join(MutestingList(), " ") != strings.Join(want, " ") {
		t.Fatalf("mutators = %v, peer lists %v", MutestingList(), want)
	}
}
