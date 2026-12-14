package mutate

import (
	"sort"
	"strings"
)

type testID struct{ Pkg, Name string }

func (t testID) String() string { return t.Pkg + "." + t.Name }

func parseID(s string) testID {
	i := strings.LastIndex(s, ".")
	return testID{Pkg: s[:i], Name: s[i+1:]}
}

func displayTests(owner string, ids []testID) []string {
	if len(ids) == 0 {
		return nil
	}
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = id.Name
		if id.Pkg != owner {
			out[i] = id.String()
		}
	}
	return out
}

func parseTests(owner string, names []string) []testID {
	if len(names) == 0 {
		return nil
	}
	out := make([]testID, len(names))
	for i, n := range names {
		out[i] = testID{Pkg: owner, Name: n}
		if strings.Contains(n, ".") {
			out[i] = parseID(n)
		}
	}
	return out
}

func sortedIDs(set map[testID]bool) []testID {
	ids := make([]testID, 0, len(set))
	for id := range set {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		if ids[i].Pkg != ids[j].Pkg {
			return ids[i].Pkg < ids[j].Pkg
		}
		return ids[i].Name < ids[j].Name
	})
	return ids
}

func toIDSet(ids []testID) map[testID]bool {
	set := make(map[testID]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	return set
}
