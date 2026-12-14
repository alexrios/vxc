package replay

// Bug is one fix with a witness, checked at the fix's own commit: the prune, select and flagged predictions scored on its tests.
// PruneSafe, SelectSafe and Flagged are null when that check could not be scored; Notes says why.
type Bug struct {
	Commit            string   `json:"commit"`
	Subject           string   `json:"subject"`
	Files             []string `json:"files"`
	Witnesses         []string `json:"witnesses"`
	OldWitnesses      []string `json:"old_witnesses"`
	PruneSafe         *bool    `json:"prune_safe"`
	PruneUnproven     bool     `json:"prune_unproven,omitempty"`
	UnprovenReason    string   `json:"unproven_reason,omitempty"`
	PinnedWitness     bool     `json:"pinned_witness,omitempty"`
	PinnedBy          []string `json:"pinned_by,omitempty"`
	PruneSafeUnpinned *bool    `json:"prune_safe_unpinned,omitempty"`
	KeptFailing       []string `json:"kept_failing,omitempty"`
	RemovedFailing    []string `json:"removed_failing,omitempty"`
	SelectSafe        *bool    `json:"select_safe"`
	SelectMissed      []string `json:"select_missed,omitempty"`
	SelectReasons     []string `json:"select_reasons,omitempty"`
	Flagged           *bool    `json:"flagged"`
	FlaggedFunctions  []string `json:"flagged_functions,omitempty"`
	Notes             []string `json:"notes,omitempty"`
}

// Discard is a fix that was examined and dropped, with the reason.
type Discard struct {
	Commit  string `json:"commit"`
	Subject string `json:"subject"`
	Reason  string `json:"reason"`
}

// Totals counts each check over the bugs where it was scored; a rate is 0 when nothing was scored.
type Totals struct {
	Bugs                  int     `json:"bugs"`
	OldWitnessBugs        int     `json:"bugs_with_old_witness"`
	PruneChecked          int     `json:"prune_checked"`
	PruneSafe             int     `json:"prune_safe"`
	PruneFalsePositives   int     `json:"prune_false_positives"`
	PruneUnproven         int     `json:"prune_unproven"`
	PruneSafeRate         float64 `json:"prune_safe_rate"`
	PinnedWitnessBugs     int     `json:"pinned_witness_bugs"`
	PruneUnpinnedChecked  int     `json:"prune_unpinned_checked"`
	PruneSafeUnpinned     int     `json:"prune_safe_unpinned"`
	PruneSafeUnpinnedRate float64 `json:"prune_safe_unpinned_rate"`
	SelectChecked         int     `json:"select_checked"`
	SelectSafe            int     `json:"select_safe"`
	SelectFalseNegatives  int     `json:"select_false_negatives"`
	SelectSafeRate        float64 `json:"select_safe_rate"`
	FlagChecked           int     `json:"flag_checked"`
	Flagged               int     `json:"flagged"`
	FlaggedRate           float64 `json:"flagged_rate"`
}

func totals(bugs []Bug) Totals {
	t := Totals{Bugs: len(bugs)}
	for _, b := range bugs {
		if len(b.OldWitnesses) > 0 {
			t.OldWitnessBugs++
		}
		if b.PruneUnproven {
			t.PruneUnproven++
		}
		if b.PruneSafe != nil {
			t.PruneChecked++
			if *b.PruneSafe {
				t.PruneSafe++
			}
		}
		if b.PinnedWitness {
			t.PinnedWitnessBugs++
		}
		if b.PruneSafeUnpinned != nil {
			t.PruneUnpinnedChecked++
			if *b.PruneSafeUnpinned {
				t.PruneSafeUnpinned++
			}
		}
		if b.SelectSafe != nil {
			t.SelectChecked++
			if *b.SelectSafe {
				t.SelectSafe++
			}
		}
		if b.Flagged != nil {
			t.FlagChecked++
			if *b.Flagged {
				t.Flagged++
			}
		}
	}
	t.PruneFalsePositives = t.PruneChecked - t.PruneSafe
	t.SelectFalseNegatives = t.SelectChecked - t.SelectSafe
	t.PruneSafeRate = rate(t.PruneSafe, t.PruneChecked)
	t.PruneSafeUnpinnedRate = rate(t.PruneSafeUnpinned, t.PruneUnpinnedChecked)
	t.SelectSafeRate = rate(t.SelectSafe, t.SelectChecked)
	t.FlaggedRate = rate(t.Flagged, t.FlagChecked)
	return t
}

func rate(n, d int) float64 {
	if d == 0 {
		return 0
	}
	return float64(n) / float64(d)
}
