package port

import (
	"fmt"
	"go/token"
	"slices"
	"strings"
	"testing"
)

func TestUniqByLineKeepsTheFirstRuleOfEachLine(t *testing.T) {
	at := func(file string, line, col int, rule string) Finding {
		return Finding{Pos: token.Position{Filename: file, Line: line, Column: col}, Rule: rule}
	}
	in := []Finding{at("a.go", 5, 6, "no-init"), at("a.go", 5, 15, "forbid-call"), at("a.go", 6, 1, "no-init"), at("b.go", 5, 1, "no-init")}
	want := []Finding{in[1], in[2], in[3]}
	got := UniqByLine(in)
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("finding %d = %v, want %v", i, got[i], want[i])
		}
	}
}

func TestUniqByLineKeepsTheRuleGolangciLintRanksFirst(t *testing.T) {
	at := func(line int, rule string) Finding {
		return Finding{Pos: token.Position{Filename: "a.go", Line: line, Column: 1}, Rule: rule}
	}
	cases := []struct {
		name string
		in   []Finding
		want []string
	}{
		{"revive over govet", []Finding{at(5, "govet"), at(5, "revive")}, []string{"revive"}},
		{"revive over govet, unsorted", []Finding{at(9, "other"), at(5, "govet"), at(5, "revive")}, []string{"other", "revive"}},
		{"errcheck over revive", []Finding{at(5, "revive"), at(5, "errcheck")}, []string{"errcheck"}},
		{"govet over ineffassign", []Finding{at(5, "ineffassign"), at(5, "govet")}, []string{"govet"}},
		{"ineffassign over staticcheck", []Finding{at(5, "staticcheck"), at(5, "ineffassign")}, []string{"ineffassign"}},
		{"gocognit over cyclop", []Finding{at(5, "cyclop"), at(5, "gocognit")}, []string{"gocognit"}},
		{"gocognit over funlen", []Finding{at(5, "funlen"), at(5, "gocognit")}, []string{"gocognit"}},
		{"gocognit over gocyclo", []Finding{at(5, "gocyclo"), at(5, "gocognit")}, []string{"gocognit"}},
		{"gocognit over nonamedreturns", []Finding{at(5, "nonamedreturns"), at(5, "gocognit")}, []string{"gocognit"}},
		{"gocyclo over cyclop", []Finding{at(5, "cyclop"), at(5, "gocyclo")}, []string{"gocyclo"}},
		{"cyclop over funlen", []Finding{at(5, "funlen"), at(5, "cyclop")}, []string{"cyclop"}},
		{"revive over unparam", []Finding{at(5, "unparam"), at(5, "revive")}, []string{"revive"}},
		{"revive over whitespace", []Finding{at(5, "whitespace"), at(5, "revive")}, []string{"revive"}},
		{"nonamedreturns over unparam", []Finding{at(5, "unparam"), at(5, "nonamedreturns")}, []string{"nonamedreturns"}},
		{"unused over govet", []Finding{at(5, "govet"), at(5, "unused")}, []string{"unused"}},
		{"nolintlint after reporters, before diagnostics", []Finding{at(5, "govet"), at(5, "nolintlint"), at(5, "unused")}, []string{"unused"}},
		{"govet over nolintlint", []Finding{at(5, "govet"), at(5, "nolintlint")}, []string{"govet"}},
		{"gomodguard_v2 over revive", []Finding{at(5, "revive"), at(5, "gomodguard_v2")}, []string{"gomodguard_v2"}},
		{"gomodguard_v2 over govet", []Finding{at(5, "govet"), at(5, "gomodguard_v2")}, []string{"gomodguard_v2"}},
	}
	for _, tc := range cases {
		got := UniqByLine(slices.Clone(tc.in))
		var rules []string
		for _, f := range got {
			rules = append(rules, f.Rule)
		}
		if !slices.Equal(rules, tc.want) {
			t.Errorf("%s: kept rules %v, want %v", tc.name, rules, tc.want)
		}
	}
}

func TestUniqByLineTiesFollowGolangciLintEmissionOrder(t *testing.T) {
	at := func(col int, rule, msg string) Finding {
		return Finding{Pos: token.Position{Filename: "a.go", Line: 5, Column: col}, Rule: rule, Message: msg}
	}
	unused := "directive `//nolint:forbidigo` is unused for linter \"forbidigo\""
	cases := []struct {
		name string
		in   []Finding
		want string
	}{
		{"goconst keeps the smallest string", []Finding{at(10, "goconst", "string `module` has 4 occurrences"), at(20, "goconst", "string `browser` has 4 occurrences")}, "string `browser` has 4 occurrences"},
		{"staticcheck main over its related entry", []Finding{at(15, "staticcheck", "SA4023(related information): the lhs"), at(36, "staticcheck", "SA4023: always true")}, "SA4023: always true"},
		{"lll over an unused directive", []Finding{at(103, "nolintlint", unused), at(1, "lll", "too long")}, "too long"},
		{"govet over an unused directive", []Finding{at(1, "nolintlint", unused), at(9, "govet", "printf: x")}, "printf: x"},
		{"govet over a nolintlint report", []Finding{at(1, "nolintlint", "directive `//nolint` should mention a linter"), at(9, "govet", "printf: x")}, "printf: x"},
		{"govet over a bare unused directive", []Finding{at(1, "nolintlint", "directive `//nolint` is unused"), at(9, "govet", "printf: x")}, "printf: x"},
		{"goconst orders a quoted string by its value", []Finding{at(10, "goconst", "string `abc` has 3 occurrences"), at(20, "goconst", "string \"zzz\\n\" has 3 occurrences")}, "string `abc` has 3 occurrences"},
		{"goconst orders a string with a backtick raw", []Finding{at(10, "goconst", "string a`b has 3 occurrences"), at(20, "goconst", "string `a` has 3 occurrences")}, "string `a` has 3 occurrences"},
	}
	for _, tc := range cases {
		got := UniqByLine(slices.Clone(tc.in))
		if len(got) != 1 || got[0].Message != tc.want {
			t.Errorf("%s: kept %v, want %q", tc.name, got, tc.want)
		}
	}
}

func TestUniqByLineAsRanksByTheLinterOfTheRule(t *testing.T) {
	at := func(rule string) Finding {
		return Finding{Pos: token.Position{Filename: "a.go", Line: 5, Column: 1}, Rule: rule}
	}
	linter := func(rule string) string {
		return map[string]string{"zz-cognitive": "gocognit", "aa-cyclomatic": "cyclop"}[rule]
	}
	got := UniqByLineAs([]Finding{at("aa-cyclomatic"), at("zz-cognitive")}, linter)
	if len(got) != 1 || got[0].Rule != "zz-cognitive" {
		t.Fatalf("kept %v, want the rule of gocognit", got)
	}
}

func TestCompareFindingsOrdersByFileLineColumnRuleAndMessage(t *testing.T) {
	at := func(file string, line, col int, rule, msg string) Finding {
		return Finding{Pos: token.Position{Filename: file, Line: line, Column: col}, Rule: rule, Message: msg}
	}
	ordered := []Finding{at("a.go", 1, 1, "a", "a"), at("a.go", 1, 1, "a", "b"), at("a.go", 1, 1, "b", "a"), at("a.go", 1, 2, "a", "a"), at("a.go", 2, 1, "a", "a"), at("b.go", 1, 1, "a", "a")}
	for i := range ordered {
		for j := range ordered {
			want := 0
			if i < j {
				want = -1
			} else if i > j {
				want = 1
			}
			if got := CompareFindings(&ordered[i], &ordered[j]); got != want {
				t.Errorf("CompareFindings(%d, %d) = %d, want %d", i, j, got, want)
			}
		}
	}
}

func TestCapSameTextKeepsTheFirstNOfEachMessage(t *testing.T) {
	var fs []Finding
	for i := 1; i <= 5; i++ {
		fs = append(fs, Finding{Pos: token.Position{Filename: "a.go", Line: i}, Message: "same"}, Finding{Pos: token.Position{Filename: "b.go", Line: i}, Message: "other"})
	}
	got := CapSameText(fs, 2, nil)
	if len(got) != 4 || got[0].Pos.Line != 1 || got[2].Pos.Line != 2 {
		t.Fatalf("got %v", got)
	}
}

func TestUniqByLineAsUsesGocriticEmissionOrder(t *testing.T) {
	first := Finding{Pos: token.Position{Filename: "a.go", Line: 3, Column: 15}, Rule: "unslice", Seq: 1}
	second := Finding{Pos: token.Position{Filename: "a.go", Line: 3, Column: 9}, Rule: "unslice", Seq: 2}
	got := UniqByLineAs([]Finding{second, first}, func(string) string { return "gocritic" })
	if len(got) != 1 || got[0] != first {
		t.Fatalf("kept %v, want the first emitted %v", got, first)
	}
}

func TestGocriticCapsFollowEmissionOrderWithinEachFile(t *testing.T) {
	at := func(file string, line, seq int, message string) Finding {
		return Finding{Pos: token.Position{Filename: file, Line: line}, Rule: "gocritic", Message: message, Seq: seq}
	}
	in := []Finding{
		at("a.go", 3, 4, "unslice: x"),
		at("a.go", 4, 2, "unslice: x"),
		{Pos: token.Position{Filename: "a.go", Line: 5}, Rule: "revive", Message: "another rule", Seq: 7},
		at("a.go", 6, 3, "unslice: x"),
		at("a.go", 7, 1, "dupArg: y"),
		at("b/b.go", 1, 1, "unslice: x"),
	}
	want := []Finding{in[1], in[2], in[3], in[4]}
	if got := CapSameText(slices.Clone(in), 2, nil); !slices.Equal(got, want) {
		t.Errorf("same text kept %v, want %v", got, want)
	}
	if got := CapPerLinter(slices.Clone(in), 3, nil); !slices.Equal(got, want) {
		t.Errorf("per linter kept %v, want %v", got, want)
	}
}

func TestARelatedFindingSortsAfterItsMainAtTheSamePosition(t *testing.T) {
	at := func(msg string) Finding {
		return Finding{Pos: token.Position{Filename: "a.go", Line: 4, Column: 9}, Rule: "staticcheck", Message: msg}
	}
	main, related := at("S1034: assigning the result"), at("S1034"+RelatedInfo+"could eliminate this type assertion")
	if !related.IsRelated() || main.IsRelated() || at("a b"+RelatedInfo).IsRelated() {
		t.Fatalf("IsRelated: related %v, main %v", related.IsRelated(), main.IsRelated())
	}
	fs := []Finding{related, main}
	SortFindings(fs)
	if fs[0] != main || fs[1] != related {
		t.Errorf("got %v", fs)
	}
}

func TestCapPerLinterCountsAnalyzerByAnalyzerThenPackageThenPosition(t *testing.T) {
	at := func(file string, line int, rule, msg string) Finding {
		return Finding{Pos: token.Position{Filename: file, Line: line, Column: 1}, Rule: rule, Message: msg}
	}
	in := []Finding{
		at("a/x.go", 1, "govet", "printf: p"),
		at("b.go", 1, "govet", "assign: a"),
		at("a/x.go", 2, "govet", "assign: a"),
		at("c.go", 1, "staticcheck", "S1002: s"),
		at("c.go", 2, "staticcheck", "QF1001: q"),
		at("c.go", 3, "staticcheck", "ST1000: t"),
		at("c.go", 4, "staticcheck", "SA4009: a"),
		at("c.go", 5, "no-init", "no init"),
		at("c.go", 6, "no-init", "no init"),
	}
	got := CapPerLinter(in, 2, nil)
	var rows []string
	for _, f := range got {
		rows = append(rows, f.Message)
	}
	want := []string{"assign: a", "assign: a", "no init", "no init", "SA4009: a", "ST1000: t"}
	if len(rows) != len(want) {
		t.Fatalf("got %v, want %v", rows, want)
	}
	seen := map[string]bool{}
	for _, m := range rows {
		seen[m] = true
	}
	for _, m := range want {
		if !seen[m] {
			t.Fatalf("got %v, want %v", rows, want)
		}
	}
}

func TestCapPerLinterCountsRelatedEntriesUnderTheirAnalyzer(t *testing.T) {
	at := func(file string, line int, msg string) Finding {
		return Finding{Pos: token.Position{Filename: file, Line: line, Column: 1}, Rule: "staticcheck", Message: msg}
	}
	in := []Finding{
		at("a.go", 1, "ST1000: package comment"),
		at("a.go", 5, "SA4009: argument x is overwritten before first use"),
		at("a.go", 6, "SA4009"+RelatedInfo+"assignment to x"),
		at("a.go", 10, "SA4009: argument y is overwritten before first use"),
		at("a.go", 11, "SA4009"+RelatedInfo+"assignment to y"),
	}
	for n, want := range map[int][]int{2: {5, 6}, 3: {5, 6, 10}, 4: {5, 6, 10, 11}, 5: {1, 5, 6, 10, 11}} {
		got := CapPerLinter(append([]Finding(nil), in...), n, nil)
		var lines []int
		for _, f := range got {
			lines = append(lines, f.Pos.Line)
		}
		if fmt.Sprint(lines) != fmt.Sprint(want) {
			t.Errorf("cap %d: got lines %v, want %v", n, lines, want)
		}
	}
}

func TestCapPerLinterKeepsARelatedEntryBehindItsMainWhereverItIsLocated(t *testing.T) {
	pos := func(line, col int) token.Position {
		return token.Position{Filename: "p/a.go", Line: line, Column: col}
	}
	main := func(line int) Finding {
		return Finding{Pos: pos(line, 25), Rule: "staticcheck", Message: "SA4023: this comparison is never true"}
	}
	lhs := func(line int) Finding {
		return Finding{Pos: pos(line, 25), Main: pos(line, 25), Nth: 1, Rule: "staticcheck", Message: "SA4023" + RelatedInfo + "the lhs of the comparison is the 1st return value of this function call"}
	}
	callee := func(line, at int, name string) Finding {
		return Finding{Pos: pos(at, 6), Main: pos(line, 25), Nth: 2, Rule: "staticcheck", Message: "SA4023" + RelatedInfo + "example.com/rel/p." + name + " never returns a nil interface value"}
	}
	in := []Finding{callee(25, 9, "newErr"), callee(27, 17, "newErr2"), main(25), lhs(25), main(27), lhs(27)}
	want := map[int][]string{
		1: {"25:25 SA4023: this comparison is never true"},
		2: {"25:25 SA4023: this comparison is never true", "25:25 SA4023(related information): the lhs of the comparison is the 1st return value of this function call"},
		3: {"9:6 SA4023(related information): example.com/rel/p.newErr never returns a nil interface value", "25:25 SA4023: this comparison is never true", "25:25 SA4023(related information): the lhs of the comparison is the 1st return value of this function call"},
		4: {"9:6 SA4023(related information): example.com/rel/p.newErr never returns a nil interface value", "25:25 SA4023: this comparison is never true", "25:25 SA4023(related information): the lhs of the comparison is the 1st return value of this function call", "27:25 SA4023: this comparison is never true"},
		5: {"9:6 SA4023(related information): example.com/rel/p.newErr never returns a nil interface value", "25:25 SA4023: this comparison is never true", "25:25 SA4023(related information): the lhs of the comparison is the 1st return value of this function call", "27:25 SA4023: this comparison is never true", "27:25 SA4023(related information): the lhs of the comparison is the 1st return value of this function call"},
	}
	for n, w := range want {
		var got []string
		for _, f := range CapPerLinter(append([]Finding(nil), in...), n, nil) {
			got = append(got, fmt.Sprintf("%d:%d %s", f.Pos.Line, f.Pos.Column, f.Message))
		}
		if !slices.Equal(got, w) {
			t.Errorf("cap %d: got\n%q\nwant\n%q", n, got, w)
		}
	}
	if got := CapPerLinter(append([]Finding(nil), in...), 6, nil); len(got) != 6 {
		t.Errorf("cap 6: got %d findings, want 6", len(got))
	}
}

func TestSamePositionFindingsOfOneRuleKeepTheirEmissionSequence(t *testing.T) {
	at := func(rule, msg string, seq int) Finding {
		return Finding{Pos: token.Position{Filename: "a.go", Line: 5, Column: 11}, Rule: rule, Message: msg, Seq: seq}
	}
	first, second := at("staticcheck", "SA5008: duplicate struct tag", 1), at("staticcheck", "SA5008: duplicate appearance", 2)
	fs := []Finding{second, first}
	SortFindings(fs)
	if fs[0] != first || fs[1] != second {
		t.Fatalf("sequence order lost: %v", fs)
	}
	if got := UniqByLine(fs); len(got) != 1 || got[0] != first {
		t.Fatalf("uniq-by-line kept %v, want the first emitted", got)
	}
	plain := []Finding{at("govet", "b", 0), at("govet", "a", 0), at("a-rule", "z", 3)}
	SortFindings(plain)
	if plain[0].Rule != "a-rule" || plain[1].Message != "a" || plain[2].Message != "b" {
		t.Fatalf("findings without a sequence sort by rule then message: %v", plain)
	}
}

func TestUniqByLineKeepsTheStaticcheckAnalyzerGolangciLintEmitsFirst(t *testing.T) {
	at := func(msg string) Finding {
		return Finding{Pos: token.Position{Filename: "a.go", Line: 5, Column: 1}, Rule: "staticcheck", Message: msg}
	}
	for _, c := range []struct{ name, want string }{
		{"ST1023 over QF1011", "ST1023: x"},
		{"SA1019 over ST1005", "SA1019: x"},
		{"ST1005 over S1000", "ST1005: x"},
		{"S1000 over QF1004", "S1000: x"},
	} {
		first, _, _ := strings.Cut(c.name, " over ")
		second := strings.Split(c.name, " over ")[1]
		for _, in := range [][]Finding{{at(first + ": x"), at(second + ": x")}, {at(second + ": x"), at(first + ": x")}} {
			got := UniqByLine(slices.Clone(in))
			if len(got) != 1 || got[0].Message != c.want {
				t.Errorf("%s: kept %v, want %q", c.name, got, c.want)
			}
		}
	}
}

func TestUniqByLineKeepsTheFindingOneAnalyzerEmitsFirst(t *testing.T) {
	field := Finding{Pos: token.Position{Filename: "a_test.go", Line: 180, Column: 73}, Rule: "staticcheck", Message: "SA1019: (p.DecryptRequest).Version is deprecated", Seq: 7}
	typ := Finding{Pos: token.Position{Filename: "a_test.go", Line: 180, Column: 51}, Rule: "staticcheck", Message: "SA1019: p.DecryptRequest is deprecated", Seq: 8}
	for _, in := range [][]Finding{{typ, field}, {field, typ}} {
		got := UniqByLine(slices.Clone(in))
		if len(got) != 1 || got[0] != field {
			t.Errorf("kept %v, want the first emitted %v", got, field)
		}
	}
}

func TestFirstPerFileKeepsTheFirstFindingOfEachNamedRuleInEachFile(t *testing.T) {
	at := func(file string, line int, rule string) Finding {
		return Finding{Pos: token.Position{Filename: file, Line: line, Column: 1}, Rule: rule}
	}
	in := []Finding{at("a.go", 1, "gofmt"), at("a.go", 2, "gofmt"), at("a.go", 2, "gci"), at("a.go", 3, "gci"), at("a.go", 4, "govet"), at("a.go", 5, "govet"), at("b.go", 1, "gofmt")}
	want := []Finding{in[0], in[2], in[4], in[5], in[6]}
	got := FirstPerFile(slices.Clone(in), []string{"gofmt", "gci"})
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if got := FirstPerFile(slices.Clone(in), nil); !slices.Equal(got, in) {
		t.Fatalf("no rules named: got %v, want all", got)
	}
}

func TestUniqByLineKeepsTheUnqueryvetFindingEmittedFirst(t *testing.T) {
	sql := Finding{Pos: token.Position{Filename: "a.go", Line: 8, Column: 26}, Rule: "unqueryvet", Message: "avoid SELECT * - explicitly specify needed columns for better performance, maintainability and stability", Seq: 1}
	builder := Finding{Pos: token.Position{Filename: "a.go", Line: 8, Column: 10}, Rule: "unqueryvet", Message: "Squirrel Select(\"*\") - explicitly specify columns", Seq: 2}
	for _, in := range [][]Finding{{builder, sql}, {sql, builder}} {
		got := UniqByLine(slices.Clone(in))
		if len(got) != 1 || got[0] != sql {
			t.Errorf("kept %v, want the first emitted %v", got, sql)
		}
	}
}
