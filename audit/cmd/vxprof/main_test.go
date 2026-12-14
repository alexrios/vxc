package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/audit/internal/prof"
)

func fixture(t *testing.T) string {
	t.Helper()
	t.Setenv("GOWORK", "off")
	root, err := filepath.Abs(filepath.Join("..", "..", "internal", "prof", "testdata", "fixture"))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func exec(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := run(context.Background(), args, &out, &errb)
	return code, out.String(), errb.String()
}

func TestTestsCommandWritesJSONAndPprof(t *testing.T) {
	dir := t.TempDir()
	pb := filepath.Join(dir, "p.pb.gz")
	code, out, errs := exec(t, "tests", "-C", fixture(t), "-format", "json", "-pprof", pb, "-who", "SlowRegexp", ".")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errs)
	}
	jsonPart := out[:strings.Index(out, "\npays ")+1]
	var doc prof.Output
	if err := json.Unmarshal([]byte(jsonPart), &doc); err != nil {
		t.Fatalf("json: %v\n%s", err, jsonPart)
	}
	if len(doc.Tests) != 3 || !strings.Contains(out, "pays ") {
		t.Errorf("tests=%d out=%s", len(doc.Tests), out)
	}
	data, err := os.ReadFile(pb)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := prof.Decode(data); err != nil {
		t.Errorf("pprof file: %v", err)
	}
}

func TestBudgetGateExitsOneOnSignificantRegression(t *testing.T) {
	budget := filepath.Join(t.TempDir(), "budget.json")
	root := fixture(t)
	if code, _, errs := exec(t, "tests", "-C", root, "-budget", budget, "-update", "-j", "1", "-format", "ai", "."); code != 0 {
		t.Fatalf("update exit %d: %s", code, errs)
	}
	if code, out, errs := exec(t, "tests", "-C", root, "-budget", budget, "-tol-wall", "1.0", "-j", "1", "-format", "ai", "."); code != 0 {
		t.Fatalf("clean check exit %d: %s\n%s", code, errs, out)
	}
	base, err := prof.LoadBaseline(budget)
	if err != nil {
		t.Fatal(err)
	}
	for id, bt := range base.Tests {
		for i := range bt.WallMS {
			bt.WallMS[i] /= 100
		}
		base.Tests[id] = bt
	}
	if err := base.Save(budget); err != nil {
		t.Fatal(err)
	}
	code, out, _ := exec(t, "tests", "-C", root, "-budget", budget, "-j", "1", "-format", "ai", ".")
	if code != 1 || !strings.Contains(out, "regression=true") {
		t.Errorf("exit %d, want 1 with a regression line:\n%s", code, out)
	}
}

func TestUnknownCommandExitsTwo(t *testing.T) {
	if code, _, _ := exec(t, "nope"); code != 2 {
		t.Errorf("exit %d", code)
	}
}

func TestBlockModeSkipsTheAllocationRun(t *testing.T) {
	code, out, errs := exec(t, "tests", "-C", fixture(t), "-block", "-mutex", "-j", "1", "-format", "json", ".")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errs)
	}
	var doc prof.Output
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("json: %v\n%s", err, out)
	}
	for _, tp := range doc.Tests {
		if tp.AllocBytes != 0 {
			t.Errorf("%s alloc %d, want none in block mode without -budget", tp.ID(), tp.AllocBytes)
		}
	}
}

func TestBlockModeKeepsAllocationUnderBudget(t *testing.T) {
	budget := filepath.Join(t.TempDir(), "budget.json")
	root := fixture(t)
	if code, _, errs := exec(t, "tests", "-C", root, "-block", "-budget", budget, "-update", "-j", "1", "-format", "ai", "."); code != 0 {
		t.Fatalf("update exit %d: %s", code, errs)
	}
	base, err := prof.LoadBaseline(budget)
	if err != nil {
		t.Fatal(err)
	}
	var allocated int
	for _, bt := range base.Tests {
		if bt.AllocBytes > 0 {
			allocated++
		}
	}
	if allocated == 0 {
		t.Errorf("budget baseline has no allocation: the gate needs it in block mode")
	}
}

func TestDetailAndQuietFlags(t *testing.T) {
	root := fixture(t)
	if code, _, errs := exec(t, "tests", "-C", root, "-detail", "huge", "./..."); code != 2 || !strings.Contains(errs, "-detail") {
		t.Errorf("bad detail: exit %d, stderr %q", code, errs)
	}
	code, out, errs := exec(t, "tests", "-C", root, "-q", "./...")
	if code != 0 || strings.Count(out, "\n") != 1 || !strings.HasPrefix(out, "tests ") {
		t.Errorf("-q: exit %d, out %q, stderr %q", code, out, errs)
	}
	code, out, errs = exec(t, "tests", "-C", root, "-detail", "summary", "./...")
	if code != 0 || !strings.HasPrefix(out, "tests ") || strings.Contains(out, "  cpu ") {
		t.Errorf("-detail summary: exit %d, out %q, stderr %q", code, out, errs)
	}
}
