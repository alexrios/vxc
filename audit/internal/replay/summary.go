package replay

import (
	"fmt"
	"io"
)

// Summarize writes a short human summary of r to w: one line per discarded fix and per bug, then the totals.
func Summarize(w io.Writer, r Result) {
	fmt.Fprintf(w, "vxaudit replay: %d fixes examined, %d witnessed, %d discarded\n", r.Examined, len(r.Bugs), len(r.Discarded))
	for _, d := range r.Discarded {
		fmt.Fprintf(w, "  discarded %s %s: %s\n", d.Commit[:12], d.Subject, d.Reason)
	}
	for _, b := range r.Bugs {
		fmt.Fprintf(w, "  %s %s  witnesses=%d prune=%s select=%s flagged=%s\n", b.Commit[:12], b.Subject, len(b.Witnesses),
			pruneVerdict(b), verdict(b.SelectSafe, "safe", "false negative"), verdict(b.Flagged, "yes", "no"))
	}
	t := r.Totals
	fmt.Fprintf(w, "prune safe %d/%d (unproven %d), select safe %d/%d, flagged %d/%d\n", t.PruneSafe, t.PruneChecked, t.PruneUnproven,
		t.SelectSafe, t.SelectChecked, t.Flagged, t.FlagChecked)
}

func pruneVerdict(b Bug) string {
	if b.PruneUnproven {
		return "unproven"
	}
	return verdict(b.PruneSafe, "safe", "false positive")
}

func verdict(v *bool, yes, no string) string {
	switch {
	case v == nil:
		return "n/a"
	case *v:
		return yes
	}
	return no
}
