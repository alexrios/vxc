package insights

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestItemsOrderAndPrompts(t *testing.T) {
	h := Health{
		Suite:     SuiteTrend{TrendPct: 40, PreviousMS: 100, RecentMS: 140},
		Regressed: []Regression{{TestTrend: TestTrend{Package: "ex/p", Name: "TestR", PreviousMS: 10, RecentMS: 30}, P: 0.01}},
		Flaky:     []FlakyScore{{Package: "ex/p", Name: "TestF", Runs: 5, Events: 1, Score: 0.1}},
		Unused:    []Ref{{Package: "ex/p", Name: "TestU", WallMS: 4}},
		Slowest:   []TestTrend{{Package: "ex/p", Name: "TestS", RecentMS: 999, TrendPct: 5}},
	}
	items := Items(h)
	var kinds []string
	for _, it := range items {
		kinds = append(kinds, it.Kind)
		if it.Prompt == "" || it.Detail == "" {
			t.Fatalf("item %s lacks prompt or detail: %+v", it.Kind, it)
		}
	}
	want := []string{KindSuite, KindRegressed, KindFlaky, KindUnused, KindSlow}
	if strings.Join(kinds, ",") != strings.Join(want, ",") {
		t.Fatalf("kinds = %v, want %v", kinds, want)
	}
}

func TestItemsSuiteBelowThresholdIsSilent(t *testing.T) {
	items := Items(Health{Suite: SuiteTrend{TrendPct: 10}})
	if len(items) != 0 {
		t.Fatalf("items = %+v, want none", items)
	}
}

func TestWriteJSONIsValid(t *testing.T) {
	h := Health{Runs: 3}
	var buf bytes.Buffer
	if err := Write(&buf, "json", h, Items(h)); err != nil {
		t.Fatal(err)
	}
	var got struct {
		Health Health `json:"health"`
		Items  []Item `json:"items"`
	}
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, buf.String())
	}
	if got.Health.Runs != 3 {
		t.Fatalf("runs = %d, want 3", got.Health.Runs)
	}
}

func TestWriteAICarriesFixPrompt(t *testing.T) {
	items := []Item{{Kind: KindFlaky, Package: "ex/p", Test: "TestF", Detail: "d", Prompt: "fix it"}}
	var buf bytes.Buffer
	if err := Write(&buf, "ai", Health{}, items); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "KIND: flaky\nTEST: ex/p TestF\nDETAIL: d\nFIX: fix it\n") {
		t.Fatalf("ai output:\n%s", buf.String())
	}
}

func TestWritePrettyAndMarkdownRun(t *testing.T) {
	h := Health{Runs: 1, Slowest: []TestTrend{{Package: "ex/p", Name: "TestS", RecentMS: 9}}}
	for _, format := range []string{"pretty", "md"} {
		var buf bytes.Buffer
		if err := Write(&buf, format, h, nil); err != nil {
			t.Fatalf("%s: %v", format, err)
		}
		if !strings.Contains(buf.String(), "TestS") {
			t.Fatalf("%s output lacks test:\n%s", format, buf.String())
		}
	}
}
