package insights

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"
)

// QuarantineFile is the name of the quarantine file at the module root.
const QuarantineFile = ".vxaudit-quarantine.json"

const dayLayout = "2006-01-02"

// Entry keeps one test out of the gate until Expires (YYYY-MM-DD), when its owner must fix it or remove it.
type Entry struct {
	Package string `json:"package"`
	Test    string `json:"test"`
	Reason  string `json:"reason"`
	Owner   string `json:"owner"`
	Expires string `json:"expires"`
}

// Quarantine is the content of the quarantine file.
type Quarantine struct {
	Version int     `json:"version"`
	Entries []Entry `json:"entries"`
}

// LoadQuarantine reads the quarantine file at path; a missing file is an empty quarantine.
func LoadQuarantine(path string) (Quarantine, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Quarantine{Version: 1}, nil
	}
	if err != nil {
		return Quarantine{}, fmt.Errorf("read quarantine: %w", err)
	}
	var q Quarantine
	if err := json.Unmarshal(data, &q); err != nil {
		return Quarantine{}, fmt.Errorf("parse quarantine %s: %w", path, err)
	}
	return q, nil
}

// SaveQuarantine writes q to path sorted by package and test, through a temporary file.
func SaveQuarantine(path string, q Quarantine) error {
	q.Version = 1
	slices.SortFunc(q.Entries, func(a, b Entry) int {
		return cmp.Or(cmp.Compare(a.Package, b.Package), cmp.Compare(a.Test, b.Test))
	})
	data, err := json.MarshalIndent(q, "", "  ")
	if err != nil {
		return fmt.Errorf("encode quarantine: %w", err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o644); err != nil {
		return fmt.Errorf("write quarantine: %w", err)
	}
	return os.Rename(tmp, path)
}

// Validate reports whether e names a test, an owner, a reason and a YYYY-MM-DD expiry.
func (e Entry) Validate() error {
	switch {
	case e.Test == "":
		return errors.New("quarantine: test is required")
	case e.Owner == "":
		return errors.New("quarantine: owner is required")
	case e.Reason == "":
		return errors.New("quarantine: reason is required")
	}
	if _, err := time.Parse(dayLayout, e.Expires); err != nil {
		return fmt.Errorf("quarantine: expires %q is not YYYY-MM-DD", e.Expires)
	}
	return nil
}

// Add returns q with e in place of any entry of the same package and test.
func (q Quarantine) Add(e Entry) Quarantine {
	out := Quarantine{Version: 1}
	for _, x := range q.Entries {
		if x.Package != e.Package || x.Test != e.Test {
			out.Entries = append(out.Entries, x)
		}
	}
	out.Entries = append(out.Entries, e)
	return out
}

// Remove returns q without the entries of test in pkg, or in every package when pkg is empty, and how many it dropped.
func (q Quarantine) Remove(pkg, test string) (Quarantine, int) {
	out := Quarantine{Version: 1}
	for _, x := range q.Entries {
		if x.Test == test && (pkg == "" || x.Package == pkg) {
			continue
		}
		out.Entries = append(out.Entries, x)
	}
	return out, len(q.Entries) - len(out.Entries)
}

// Split returns the entries still active on day and those whose expiry day has passed.
func (q Quarantine) Split(day time.Time) (active, expired []Entry, err error) {
	today := day.UTC().Truncate(24 * time.Hour)
	for _, e := range q.Entries {
		until, err := time.Parse(dayLayout, e.Expires)
		if err != nil {
			return nil, nil, fmt.Errorf("quarantine %s %s: expires %q is not YYYY-MM-DD", e.Package, e.Test, e.Expires)
		}
		if today.After(until) {
			expired = append(expired, e)
		} else {
			active = append(active, e)
		}
	}
	return active, expired, nil
}

// SkipPattern returns the go test -skip regular expression that excludes the names of entries, or ^$ when there are none.
func SkipPattern(entries []Entry) string {
	names := map[string]bool{}
	for _, e := range entries {
		names[regexp.QuoteMeta(e.Test)] = true
	}
	if len(names) == 0 {
		return "^$"
	}
	list := make([]string, 0, len(names))
	for n := range names {
		list = append(list, n)
	}
	slices.Sort(list)
	return "^(" + strings.Join(list, "|") + ")$"
}

// FromFlaky turns flaky scores into quarantine entries owned by owner, expiring on expires.
func FromFlaky(scores []FlakyScore, owner, reason, expires string) []Entry {
	out := make([]Entry, 0, len(scores))
	for _, s := range scores {
		out = append(out, Entry{Package: s.Package, Test: s.Name, Reason: reason, Owner: owner, Expires: expires})
	}
	return out
}

// DefaultExpiry returns the day that is days after now, as YYYY-MM-DD.
func DefaultExpiry(now time.Time, days int) string {
	return now.UTC().AddDate(0, 0, days).Format(dayLayout)
}
