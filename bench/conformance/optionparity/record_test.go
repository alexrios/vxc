package optionparity

import (
	"context"
	"flag"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/vxc/bench/conformance"
)

var (
	defaultsOnly = flag.Bool("record-defaults", false, "record only @defaults for existing scenarios, optionally selected with -linters")
	record       = flag.Bool("record", false, "run golangci-lint on each probed linter's fixtures and rewrite scenarios/ and coverage.json")
	only         = flag.String("linters", "", "comma-separated linters to record (default: every linter of Probes)")
	seed         = flag.Bool("seed-allowlist", false, "with -record, rewrite allowlist.txt with every point left uncovered")
	workers      = flag.Int("workers", 4, "probes run in parallel by -record")
	refresh      = flag.Bool("refresh", false, "run golangci-lint again on every recording (of -linters, when set) and rewrite them with what it prints now on standard error; nothing is written when a run fails, crashes, times out or prints another exit code, output, rewritten file or a new error line")
)

const allowlistHeader = `# Points of inventory.json that no scenario covers yet, one per line: linter, point, reason.
# The gate fails on a point that is neither covered (coverage.json) nor listed here, and on a listed point that is
# covered: the list only shrinks. Add a fixture or a probe value, run the recorder, then delete the line.
`

func TestRefresh(t *testing.T) {
	if !*refresh {
		return
	}
	ctx := context.Background()
	if _, err := conformance.Pinned("golangci-lint")(ctx); err != nil {
		t.Fatal(err)
	}
	inv, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	rec := &Recorder{Dir: ".", Workers: *workers, Log: testWriter{t}, Env: os.Environ(), Now: time.Now}
	var names []string
	if *only != "" {
		names = strings.Split(*only, ",")
	}
	if err := rec.Refresh(ctx, inv, names); err != nil {
		t.Fatal(err)
	}
}

func TestRecord(t *testing.T) {
	if !*record && !*defaultsOnly {
		probedAreRecorded(t)
		return
	}
	ctx := context.Background()
	if _, err := conformance.Pinned("golangci-lint")(ctx); err != nil {
		t.Fatal(err)
	}
	inv, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	if *only != "" {
		names = strings.Split(*only, ",")
		for _, name := range names {
			if _, ok := inv.Find(name); !ok {
				t.Fatalf("%s is not in the inventory", name)
			}
		}
	} else if !*defaultsOnly {
		names = slices.Sorted(maps.Keys(Probes))
	}
	rec := &Recorder{Root: filepath.Join("..", "..", ".."), ModCache: modCache(t), Dir: ".", Workers: *workers, Log: testWriter{t}, Env: os.Environ(), Now: time.Now}
	if *defaultsOnly {
		miss, err := rec.recordDefaults(ctx, inv, names)
		if err != nil {
			t.Fatal(err)
		}
		for _, u := range miss {
			t.Errorf("%s %s %s", u.Linter, u.Point, u.Reason)
		}
		return
	}
	got, uncovered, err := rec.Record(ctx, inv, names)
	if err != nil {
		t.Fatal(err)
	}
	cov, err := ReadCoverage("coverage.json")
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if cov == nil {
		cov = Coverage{}
	}
	maps.Copy(cov, got)
	if err := WriteCoverage("coverage.json", cov); err != nil {
		t.Fatal(err)
	}
	if !*seed {
		return
	}
	var entries []Entry
	for _, u := range uncovered {
		entries = append(entries, Entry{Linter: u.Linter, Key: u.Point, Reason: u.Reason})
	}
	for _, l := range inv.Linters {
		if _, probed := Probes[l.Name]; probed {
			continue
		}
		for _, p := range l.Points {
			entries = append(entries, Entry{Linter: l.Name, Key: p.ID, Reason: "not probed yet: add a Probes table in tables.go"})
		}
	}
	if err := WriteList("allowlist.txt", allowlistHeader, entries); err != nil {
		t.Fatal(err)
	}
}

func probedAreRecorded(t *testing.T) {
	t.Helper()
	inv, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	cov, err := ReadCoverage("coverage.json")
	if err != nil {
		t.Fatal(err)
	}
	for name := range Probes {
		if _, ok := inv.Find(name); !ok {
			t.Errorf("Probes names %s, which is not in inventory.json", name)
		}
		if _, ok := cov[name]; !ok {
			t.Errorf("Probes names %s, which has never been recorded: go test ./conformance/optionparity -run '^TestRecord$' -record -linters %s", name, name)
		}
	}
}

type testWriter struct{ t *testing.T }

func (w testWriter) Write(p []byte) (int, error) {
	w.t.Log(strings.TrimRight(string(p), "\n"))
	return len(p), nil
}
