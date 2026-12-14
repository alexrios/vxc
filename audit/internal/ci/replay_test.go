package ci

import (
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/audit/internal/selecttest"
)

func TestSummarizeReplayReportsWallAndMisses(t *testing.T) {
	m := selecttest.Measurement{Commits: []selecttest.CommitResult{
		{SHA: "aaaaaaaaaaaa", FullMS: []int64{1000, 1000}, CIMS: []int64{400, 400}},
		{SHA: "bbbbbbbbbbbb", FullMS: []int64{2000}, CIMS: []int64{1000}, Diff: 1, CIMisses: []string{"p.TestX"}, CIUnseen: []string{"p.TestOld"}},
		{SHA: "cccccccccccc", Skipped: "boom"},
	}}
	out := SummarizeReplay("fx", m)
	for _, want := range []string{"2 commits measured, 1 skipped", "misses 1", "unseen steady failures 1", "UNSEEN bbbbbbbbbb p.TestOld", "MISS bbbbbbbbbb p.TestX", "pooled 53.3%"} {
		if !strings.Contains(out, want) {
			t.Errorf("summary lacks %q:\n%s", want, out)
		}
	}
}

func TestSummarizeReplayReportsTheForcedSelectionColumn(t *testing.T) {
	m := selecttest.Measurement{Commits: []selecttest.CommitResult{
		{SHA: "aaaaaaaaaaaa", FullMS: []int64{1000}, CIMS: []int64{1000}, ForcedMS: []int64{400}, ForcedStages: []selecttest.CIStage{{Mode: "selected", RunMS: 300}}, ForcedMisses: []string{"p.TestX"}, ForcedUnseen: []string{"p.TestY"}},
	}}
	out := SummarizeReplay("fx", m)
	for _, want := range []string{"vxaudit ci, selection forced", "forced selection: misses 1, unseen steady failures 1", "FMISS aaaaaaaaaa p.TestX", "FUNSEEN aaaaaaaaaa p.TestY", "modes selected 1"} {
		if !strings.Contains(out, want) {
			t.Errorf("summary lacks %q:\n%s", want, out)
		}
	}
}
