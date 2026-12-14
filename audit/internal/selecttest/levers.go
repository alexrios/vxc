package selecttest

import (
	"fmt"
	"strings"
)

// Levers turns on the selection refinements that are off by default; each one only ever narrows the selection.
type Levers struct {
	Dead     bool
	Decl     bool
	NonGo    bool
	TestDecl bool
}

// AllLevers turns every refinement on.
var AllLevers = Levers{Dead: true, Decl: true, NonGo: true, TestDecl: true}

// ParseLevers reads a comma list of dead, decl, nongo and testdecl, or "all" or "none".
func ParseLevers(s string) (Levers, error) {
	var l Levers
	for _, name := range strings.Split(s, ",") {
		switch strings.TrimSpace(name) {
		case "", "none":
		case "all":
			l = AllLevers
		case "dead":
			l.Dead = true
		case "decl":
			l.Decl = true
		case "nongo":
			l.NonGo = true
		case "testdecl":
			l.TestDecl = true
		default:
			return Levers{}, fmt.Errorf("unknown lever %q: want dead, decl, nongo, testdecl, all or none", name)
		}
	}
	return l, nil
}

// String is the form ParseLevers reads back.
func (l Levers) String() string {
	var parts []string
	for _, p := range []struct {
		on   bool
		name string
	}{{l.Dead, "dead"}, {l.Decl, "decl"}, {l.NonGo, "nongo"}, {l.TestDecl, "testdecl"}} {
		if p.on {
			parts = append(parts, p.name)
		}
	}
	if len(parts) == 0 {
		return "none"
	}
	return strings.Join(parts, ",")
}
