package compat

import "testing"

const parityFile = `package p

import "errors"

func F(a, b int, s string) (int, error) {
	x := 0
	x = a
	x += 2
	s = "lit"
	if a != 0 {
		return 0, errors.New(s + "x")
	}
	switch a {
	case 1:
		x = b
	default:
		x = a + b
	}
	return x * 2, nil
}
`

func parityProfile() *GorgonProfile {
	return NewGorgonProfile("", func(string) []byte { return []byte(parityFile) })
}

func TestMissingUnviableSitesFollowTheEnabledOperatorsAndThePeerRules(t *testing.T) {
	have := []Mutant{{File: "p.go", Type: "arithmetic_flip", Line: 100, Column: 1}, {File: "p.go", Type: "assignment_operator", Line: 100, Column: 1}}
	got := map[string]int{}
	for _, m := range parityProfile().MissingUnviableSites(have) {
		got[m.Type]++
		if m.Status != NotViable {
			t.Fatalf("%s is %v, want not viable", m.Type, m.Status)
		}
	}
	want := map[string]int{"arithmetic_flip": 2, "assignment_operator": 4}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: %d, want %d (%v)", k, got[k], v, got)
		}
	}
	if got["switch_remove_default"] != 0 {
		t.Errorf("switch_remove_default is not enabled, yet %d were listed", got["switch_remove_default"])
	}
}

func TestPanicCallsOnlyDuplicateWhenCallRemovalIsEnabled(t *testing.T) {
	panics := []Mutant{{Type: "panic_removal", Line: 3}}
	if got := panicCalls(panics); len(got) != 0 {
		t.Fatalf("call removal is off, got %v", got)
	}
	got := panicCalls(append(panics, Mutant{Type: "function_call_removal", Line: 1}))
	if len(got) != 1 || got[0].Type != "function_call_removal" || got[0].Line != 3 {
		t.Fatalf("got %v", got)
	}
}

func TestAssignmentRuleKeepsOnlyThePeerShapes(t *testing.T) {
	p := parityProfile()
	cases := map[string]struct {
		line, col int
		keep      bool
	}{
		"ident rhs":      {7, 2, true},
		"compound":       {8, 2, true},
		"string literal": {9, 2, false},
	}
	for name, c := range cases {
		if got := p.assignRule(Mutant{File: "p.go", Line: c.line, Column: c.col}); got != c.keep {
			t.Errorf("%s: %v, want %v", name, got, c.keep)
		}
	}
}

func TestARenamedParameterDeclarationIsNotViableAndCarriesItsReplacement(t *testing.T) {
	have := []Mutant{{File: "p.go", Operator: "variable-replacement", Line: 100, Column: 1}}
	var decls, notViable int
	for _, m := range parityProfile().MissingVariableSites(have) {
		if m.Replacement == "" || m.Original == "" {
			t.Fatalf("site %d:%d lacks its rename: %+v", m.Line, m.Column, m)
		}
		if m.Line == 5 && m.Column <= 12 {
			decls++
			if m.Status == NotViable {
				notViable++
			}
		}
	}
	if decls == 0 || decls != notViable {
		t.Fatalf("declarations %d, not viable %d", decls, notViable)
	}
}

func TestAUseRenamedToAVariableDeclaredLaterIsNotViable(t *testing.T) {
	src := "package p\n\nfunc F(space [16]byte, data []byte) [16]byte {\n\t_ = space[:]\n\tvar out [16]byte\n\tcopy(out[:], data)\n\treturn out\n}\n"
	p := NewGorgonProfile("", func(string) []byte { return []byte(src) })
	have := []Mutant{{File: "p.go", Operator: "variable-replacement", Line: 100, Column: 1}}
	var late, seen int
	for _, m := range p.MissingVariableSites(have) {
		if m.Original == "space" && m.Replacement == "out" && m.Line == 4 {
			seen++
			if m.Status == NotViable {
				late++
			}
		}
	}
	if seen == 0 || seen != late {
		t.Fatalf("uses renamed to a later declaration: %d seen, %d not viable", seen, late)
	}
}
