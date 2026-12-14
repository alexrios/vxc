package insights

import "fmt"

// Kinds of Item: the suite trend, a regression, a flaky test, an unused test and a slow test.
const (
	KindSuite     = "suite"
	KindRegressed = "regressed"
	KindFlaky     = "flaky"
	KindUnused    = "unused"
	KindSlow      = "slow"
)

// Item is one finding of the history, with a prompt an AI agent can act on as it stands.
type Item struct {
	Kind    string `json:"kind"`
	Package string `json:"package,omitempty"`
	Test    string `json:"test,omitempty"`
	Detail  string `json:"detail"`
	Prompt  string `json:"prompt"`
}

// Items turns a Health into findings in a fixed order: suite, regressed, flaky, unused, then slow.
func Items(h Health) []Item {
	var out []Item
	if h.Suite.TrendPct >= suiteAlertPct {
		out = append(out, Item{Kind: KindSuite, Detail: fmt.Sprintf("suite wall median rose %.0f%% (%.0f ms to %.0f ms)", h.Suite.TrendPct, h.Suite.PreviousMS, h.Suite.RecentMS),
			Prompt: "The whole test suite got slower over the last 10 runs. Find the commits that added the cost (vxaudit insights per-test trends), make the slowest added test cheaper or narrower, and keep every assertion."})
	}
	for _, r := range h.Regressed {
		out = append(out, testItem(KindRegressed, r.Package, r.Name, fmt.Sprintf("median %.0f ms to %.0f ms (p=%.3f)", r.PreviousMS, r.RecentMS, r.P),
			fmt.Sprintf("Test %s in %s got more than twice as slow (median %.0f ms before, %.0f ms now, one-sided Mann-Whitney p=%.3f). Find the change that made it slow (git log -p on the test and the code it calls), restore the old cost without weakening its assertions, and add a budget test for it.", r.Name, r.Package, r.PreviousMS, r.RecentMS, r.P)))
	}
	for _, f := range h.Flaky {
		out = append(out, testItem(KindFlaky, f.Package, f.Name, fmt.Sprintf("%d flip(s) in %d run(s), Wilson lower bound %.2f", f.Events, f.Runs, f.Score),
			fmt.Sprintf("Test %s in %s failed then passed across runs (%d flip(s) in %d runs). Find the source of nondeterminism (time, map order, shared state, ports, goroutine ordering), fix it so the test is deterministic, and add a regression test. Quarantine it only if the fix cannot land now: vxaudit quarantine add.", f.Name, f.Package, f.Events, f.Runs)))
	}
	for _, u := range h.Unused {
		out = append(out, testItem(KindUnused, u.Package, u.Name, fmt.Sprintf("never failed and kills no unique mutant (%d ms)", u.WallMS),
			fmt.Sprintf("Test %s in %s never failed in the recorded runs and kills no mutant that another test does not kill (%d ms per run). Check that it covers no behaviour the others miss; if so, delete it, otherwise add the assertion that would make it kill a mutant.", u.Name, u.Package, u.WallMS)))
	}
	for _, s := range h.Slowest {
		out = append(out, testItem(KindSlow, s.Package, s.Name, fmt.Sprintf("median %.0f ms, trend %+.0f%%", s.RecentMS, s.TrendPct),
			fmt.Sprintf("Test %s in %s is among the slowest of the suite (median %.0f ms, trend %+.0f%% over 10 runs). Remove redundant setup, share fixtures that are read only, or replace sleeps with synchronisation, keeping every assertion.", s.Name, s.Package, s.RecentMS, s.TrendPct)))
	}
	return out
}

func testItem(kind, pkg, name, detail, prompt string) Item {
	return Item{Kind: kind, Package: pkg, Test: name, Detail: detail, Prompt: prompt}
}
