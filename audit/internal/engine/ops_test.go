package engine

import (
	"go/ast"
	"go/importer"
	"go/token"
	"go/types"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
)

var (
	sourceOnce sync.Once
	sourceFset *token.FileSet
	sourceImp  types.Importer
)

func realImporter() (*token.FileSet, types.Importer) {
	sourceOnce.Do(func() {
		sourceFset = token.NewFileSet()
		sourceImp = importer.ForCompiler(sourceFset, "source", nil)
	})
	return sourceFset, sourceImp
}

const opsPrelude = "package demo\n\nimport (\n\t\"errors\"\n\t\"time\"\n)\n\nvar (\n\t_ = errors.New\n\t_ = time.Second\n)\n\nfunc vxauditMutant() int { return 0 }\n\n"

func typeErrors(t *testing.T, src string) []string {
	t.Helper()
	fset, imp := realImporter()
	typed, err := TypeCheckWith(fset, imp, "demo", map[string][]byte{"demo.go": []byte(src)})
	if err != nil {
		t.Fatalf("parse: %v\n%s", err, src)
	}
	return typed.Errs
}

func collectOps(t *testing.T, src string, ops ...string) []Site {
	t.Helper()
	fset, imp := realImporter()
	typed, err := TypeCheckWith(fset, imp, "demo", map[string][]byte{"demo.go": []byte(src)})
	if err != nil {
		t.Fatal(err)
	}
	if len(typed.Errs) > 0 {
		t.Fatalf("fixture does not compile: %v", typed.Errs)
	}
	set := OpSet{}
	for _, op := range ops {
		set[op] = true
	}
	var sites []Site
	for _, decl := range typed.Files["demo.go"].Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil || fn.Name.Name == "vxauditMutant" {
			continue
		}
		found, _ := Collect(typed.Fset, []byte(src), fn.Body, Config{Ops: set, Typed: typed, File: "demo.go", Signature: fn.Type})
		sites = append(sites, found...)
	}
	return sites
}

func applyReal(src string, edits []TextEdit) string {
	sorted := slices.Clone(edits)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Start > sorted[j].Start })
	out := src
	for _, e := range sorted {
		out = out[:e.Start] + e.Text + out[e.End:]
	}
	return out
}

func schemata(src string, sites []Site) string {
	var edits []Edit
	for i, s := range sites {
		for _, pc := range s.Placements() {
			edits = append(edits, Edit{Start: pc.Start, End: pc.End, Rank: Rank(s.Operator), ID: i + 1, Wrap: pc.Wrap})
		}
	}
	return string(ApplyEdits([]byte(src), edits))
}

type opCase struct {
	name    string
	op      string
	body    string
	changes [][]string
	noBuild bool
}

func runCases(t *testing.T, cases []opCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			src := opsPrelude + c.body + "\n"
			sites := collectOps(t, src, c.op)
			var got []string
			for _, s := range sites {
				got = append(got, applyReal(src, s.Real))
			}
			var want []string
			for _, ch := range c.changes {
				mutated := src
				for i := 0; i < len(ch); i += 2 {
					if !strings.Contains(mutated, ch[i]) {
						t.Fatalf("case text %q not in source", ch[i])
					}
					mutated = strings.Replace(mutated, ch[i], ch[i+1], 1)
				}
				want = append(want, mutated)
			}
			if !slices.Equal(got, want) {
				t.Fatalf("real mutants differ\n got: %q\nwant: %q", got, want)
			}
			if !c.noBuild {
				for i, m := range got {
					if errs := typeErrors(t, m); len(errs) > 0 {
						t.Errorf("real mutant %d does not compile: %v\n%s", i, errs, m)
					}
				}
			}
			if len(sites) == 0 {
				return
			}
			if errs := typeErrors(t, schemata(src, sites)); len(errs) > 0 {
				t.Errorf("schemata form does not compile: %v\n%s", errs, schemata(src, sites))
			}
		})
	}
}

func TestGorgonSplitClasses(t *testing.T) {
	runCases(t, []opCase{
		{"arith flip add", ArithFlip, "func F(a, b int) int { return a + b }", [][]string{{"a + b", "a - b"}}, false},
		{"arith flip quo", ArithFlip, "func F(a, b int) int { return a / b }", [][]string{{"a / b", "a * b"}}, false},
		{"arith flip leaves rem to binary math", ArithFlip, "func F(a, b int) int { return a % b }", nil, false},
		{"binary math rem", BinaryMath, "func F(a, b int) int { return a % b }", [][]string{{"a % b", "a * b"}}, false},
		{"binary math leaves mul alone", BinaryMath, "func F(a, b int) int { return a * b }", nil, false},
		{"binary math leaves add alone", BinaryMath, "func F(a, b int) int { return a + b }", nil, false},
		{"binary math and", BinaryMath, "func F(a, b int) int { return a & b }", [][]string{{"a & b", "a | b"}}, false},
		{"binary math or", BinaryMath, "func F(a, b int) int { return a | b }", [][]string{{"a | b", "a & b"}}, false},
		{"binary math skips xor", BinaryMath, "func F(a, b int) int { return a ^ b }", nil, false},
		{"binary math skips andnot", BinaryMath, "func F(a, b int) int { return a &^ b }", nil, false},
		{"binary math shift left", BinaryMath, "func F(a int, n uint) int { return a << n }", [][]string{{"a << n", "a >> n"}}, false},
		{"binary math shift right", BinaryMath, "func F(a int, n uint) int { return a >> n }", [][]string{{"a >> n", "a << n"}}, false},
		{"unary plus", UnaryPlus, "func F(a int) int { return +a }", [][]string{{"+a", "-a"}}, false},
		{"unary plus leaves minus to invert negatives", UnaryPlus, "func F(a int) int { return -a }", nil, false},
		{"invert negatives leaves plus alone", InvertNegatives, "func F(a int) int { return +a }", nil, false},
	})
}

func TestGorgonPeerClasses(t *testing.T) {
	runCases(t, []opCase{
		{"if negate", IfNegate, "func F(a int) int {\n\tif a > 1 {\n\t\treturn 1\n\t}\n\treturn 0\n}", [][]string{{"a > 1", "!(a > 1)"}}, false},
		{"if negate skips unary", IfNegate, "func F(a bool) int {\n\tif !a {\n\t\treturn 1\n\t}\n\treturn 0\n}", nil, false},
		{"for true", ForTrue, "func F(n int) int {\n\tfor n > 0 {\n\t\tn--\n\t}\n\treturn n\n}", [][]string{{"n > 0", "true"}}, false},
		{"error return nil", ErrorReturnNil, "func F(a int) (int, error) {\n\tif a > 1 {\n\t\treturn 0, errors.New(\"x\")\n\t}\n\treturn a, nil\n}", [][]string{{"errors.New(\"x\")", "nil"}}, false},
		{"error return nil skips nil", ErrorReturnNil, "func F(a int) (int, error) { return a, nil }", nil, false},
		{"error return nil needs error result", ErrorReturnNil, "func F(a int) (int, any) { return a, errors.New(\"x\") }", nil, false},
		{"zero literal bool", ZeroLiteral, "func F() bool { return true }", [][]string{{"true", "false"}}, false},
		{"zero literal string", ZeroLiteral, "func F() string { return \"a\" }", [][]string{{"\"a\"", "\"\""}}, false},
		{"zero literal int", ZeroLiteral, "func F() int { return 7 }", [][]string{{"7", "0"}}, false},
		{"zero literal skips errors.New", ZeroLiteral, "func F() error { return errors.New(\"x\") }", nil, false},
		{"zero literal skips identifiers", ZeroLiteral, "func F(a int) int { return a }", nil, false},
		{"case body swap", CaseBodySwap, "func F(a int) int {\n\tswitch a {\n\tcase 1:\n\t\treturn 10\n\tcase 2:\n\t\treturn 20\n\t}\n\treturn 0\n}", [][]string{{"return 10", "return 20"}, {"return 20", "return 10"}}, false},
	})
}

func TestGorgonSplitClassesNeverDuplicateTheGremlinsOnes(t *testing.T) {
	src := "func F(a, b int, n uint) int { return a + b%a&b<<n }"
	count := func(ops ...string) int { return len(collectOps(t, opsPrelude+src+"\n", ops...)) }
	if both, one := count(Arith, ArithFlip, BinaryMath, InvertBitwise, Cond), count(Arith, InvertBitwise, Cond); both != one {
		t.Fatalf("split classes added %d sites over %d", both-one, one)
	}
}

func TestGremlinsClasses(t *testing.T) {
	runCases(t, []opCase{
		{"negative int", InvertNegatives, "func F(a int) int { return -a }", [][]string{{"-a", "+a"}}, false},
		{"negative named float", InvertNegatives, "func F(a float64) float64 { return -a * 2 }", [][]string{{"-a", "+a"}}, false},
		{"negative duration", InvertNegatives, "func F(d time.Duration) time.Duration { return -d }", [][]string{{"-d", "+d"}}, false},
		{"negative constant zero skipped", InvertNegatives, "func F() int { return -0 }", nil, false},
		{"negative string-free", InvertNegatives, "func F(a, b int) int { return a - b }", nil, false},
		{"assign add", InvertAssignments, "func F(a, b int) int { a += b; return a }", [][]string{{"a += b", "a -= b"}}, false},
		{"assign sub", InvertAssignments, "func F(a, b int) int { a -= b; return a }", [][]string{{"a -= b", "a += b"}}, false},
		{"assign mul", InvertAssignments, "func F(a, b int) int { a *= b; return a }", [][]string{{"a *= b", "a /= b"}}, false},
		{"assign quo", InvertAssignments, "func F(a, b float64) float64 { a /= b; return a }", [][]string{{"a /= b", "a *= b"}}, false},
		{"assign quo by constant zero skipped", InvertAssignments, "func F(a float64) float64 { a *= 0; return a }", nil, false},
		{"assign string concat skipped", InvertAssignments, "func F(a, b string) string { a += b; return a }", nil, false},
		{"assign for post", InvertAssignments, "func F(n int) int {\n\tt := 0\n\tfor i := 0; i < n; i += 2 {\n\t\tt++\n\t}\n\treturn t\n}", [][]string{{"i += 2", "i -= 2"}}, false},
		{"bitwise and", InvertBitwise, "func F(a, b int) int { return a & b }", [][]string{{"a & b", "a | b"}}, false},
		{"bitwise or", InvertBitwise, "func F(a, b uint8) uint8 { return a | b }", [][]string{{"a | b", "a & b"}}, false},
		{"bitwise xor", InvertBitwise, "func F(a, b int) int { return a ^ b }", [][]string{{"a ^ b", "a & b"}}, false},
		{"bitwise andnot", InvertBitwise, "func F(a, b int) int { return a &^ b }", [][]string{{"a &^ b", "a & b"}}, false},
		{"bitwise shift left", InvertBitwise, "func F(a int, n uint) int { return a << n }", [][]string{{"a << n", "a >> n"}}, false},
		{"bitwise shift right constant count", InvertBitwise, "func F(a int) int { return a >> 3 }", [][]string{{"a >> 3", "a << 3"}}, false},
		{"bitwise constant expression skipped", InvertBitwise, "func F() int { return 1 << 3 }", nil, false},
		{"bwassign and", InvertBwassign, "func F(a, b int) int { a &= b; return a }", [][]string{{"a &= b", "a |= b"}}, false},
		{"bwassign or", InvertBwassign, "func F(a, b int) int { a |= b; return a }", [][]string{{"a |= b", "a &= b"}}, false},
		{"bwassign xor", InvertBwassign, "func F(a, b int) int { a ^= b; return a }", [][]string{{"a ^= b", "a &= b"}}, false},
		{"bwassign andnot", InvertBwassign, "func F(a, b int) int { a &^= b; return a }", [][]string{{"a &^= b", "a &= b"}}, false},
		{"bwassign shifts", InvertBwassign, "func F(a int, n uint) int { a <<= n; a >>= n; return a }", [][]string{{"a <<= n", "a >>= n"}, {"a >>= n", "a <<= n"}}, false},
		{"loopctrl break", InvertLoopctrl, "func F(n int) int {\n\tfor i := 0; i < n; i++ {\n\t\tif i > 2 {\n\t\t\tbreak\n\t\t}\n\t}\n\treturn n\n}", [][]string{{"break", "continue"}}, false},
		{"loopctrl continue", InvertLoopctrl, "func F(n int) int {\n\tfor i := 0; i < n; i++ {\n\t\tif i > 2 {\n\t\t\tcontinue\n\t\t}\n\t}\n\treturn n\n}", [][]string{{"continue", "break"}}, false},
		{"loopctrl break in switch skipped", InvertLoopctrl, "func F(n int) int {\n\tfor i := 0; i < n; i++ {\n\t\tswitch i {\n\t\tcase 1:\n\t\t\tbreak\n\t\t}\n\t}\n\treturn n\n}", nil, false},
		{"loopctrl labeled skipped", InvertLoopctrl, "func F(n int) int {\nouter:\n\tfor i := 0; i < n; i++ {\n\t\tfor {\n\t\t\tbreak outer\n\t\t}\n\t}\n\treturn n\n}", nil, false},
		{"assign compound int", AssignCompound, "func F(a, b int) int { a = b; return a }", [][]string{{"a = b", "a += b"}}, false},
		{"assign compound string", AssignCompound, "func F(a, b string) string { a = b; return a }", [][]string{{"a = b", "a += b"}}, false},
		{"assign compound bool skipped", AssignCompound, "func F(a, b bool) bool { a = b; return a }", nil, false},
		{"assign compound define skipped", AssignCompound, "func F(b int) int { a := b; return a }", nil, false},
		{"assign compound blank skipped", AssignCompound, "func F(b int) { _ = b }", nil, false},
		{"assign compound multi skipped", AssignCompound, "func F(a, b int) (int, int) { a, b = b, a; return a, b }", nil, false},
		{"self assignment add", RemoveSelfAssignments, "func F(a, b int) int { a += b; return a }", [][]string{{"a += b", "a = b"}}, false},
		{"self assignment string", RemoveSelfAssignments, "func F(a, b string) string { a += b; return a }", [][]string{{"a += b", "a = b"}}, false},
		{"self assignment shift skipped", RemoveSelfAssignments, "func F(a int, n uint) int { a <<= n; return a }", nil, false},
	})
}

func TestGoMutestingClasses(t *testing.T) {
	runCases(t, []opCase{
		{"remove assignment", StatementRemove, "func F(a, b int) int {\n\tx := a\n\tx = b\n\treturn x\n}", [][]string{{"x = b", "_, _ = x, b"}}, false},
		{"remove call statement", StatementRemove, "func F(a []int) {\n\tcopy(a, a)\n}", [][]string{{"copy(a, a)", "_, _ = a, a"}}, false},
		{"remove incdec statement", StatementRemove, "func F(a int) int {\n\ta++\n\treturn a\n}", [][]string{{"a++", "_ = a"}}, false},
		{"define is not removed", StatementRemove, "func F(a int) int {\n\tx := a\n\treturn x\n}", nil, false},
		{"branch if", BranchIf, "func F(a int) int {\n\tif a > 1 {\n\t\ta = 2\n\t}\n\treturn a\n}", [][]string{{"a = 2", "_ = a"}}, false},
		{"branch if in tail skipped", BranchIf, "func F(a int) int {\n\tif a > 1 {\n\t\treturn 2\n\t} else {\n\t\treturn 3\n\t}\n}", nil, false},
		{"branch else", BranchElse, "func F(a int) int {\n\tif a > 1 {\n\t\ta = 2\n\t} else {\n\t\ta = 3\n\t}\n\treturn a\n}", [][]string{{"a = 3", "_ = a"}}, false},
		{"branch else-if chain skipped", BranchElse, "func F(a int) int {\n\tif a > 1 {\n\t\ta = 2\n\t} else if a > 0 {\n\t\ta = 3\n\t}\n\treturn a\n}", nil, false},
		{"branch case", BranchCase, "func F(a int) int {\n\tswitch a {\n\tcase 1:\n\t\ta = 2\n\tdefault:\n\t\ta = 3\n\t}\n\treturn a\n}", [][]string{{"a = 2", "_ = a"}, {"a = 3", "_ = a"}}, false},
		{"expression remove and", ExpressionRemove, "func F(a, b bool) bool { return a && b }", [][]string{{"a && b", "true && b"}, {"a && b", "a && true"}}, false},
		{"expression remove or", ExpressionRemove, "func F(a, b bool) bool { return a || b }", [][]string{{"a || b", "false || b"}, {"a || b", "a || false"}}, false},
		{"loop break", LoopBreak, "func F(n int) int {\n\tt := 0\n\tfor i := 0; i < n; i++ {\n\t\tt += i\n\t}\n\treturn t\n}", [][]string{{"{\n\t\tt += i", "{ break; \n\t\tt += i"}}, false},
		{"loop break on infinite tail loop skipped", LoopBreak, "func F() int {\n\tfor {\n\t\tif mutantTick() {\n\t\t\treturn 1\n\t\t}\n\t}\n}\n\nfunc mutantTick() bool { return true }", nil, false},
		{"loop condition", LoopCondition, "func F(n int) int {\n\tt := 0\n\tfor i := 0; i < n; i++ {\n\t\tt += i\n\t}\n\treturn t\n}", [][]string{{"i < n", "1 < 1"}}, false},
		{"numbers incrementer", NumbersIncrementer, "func F(a int) int { return a + 1 }", [][]string{{"1", "2"}}, false},
		{"numbers decrementer", NumbersDecrementer, "func F(a int) int { return a + 1 }", [][]string{{"1", "0"}}, false},
		{"numbers float", NumbersIncrementer, "func F(a float64) float64 { return a * 0.5 }", [][]string{{"0.5", "1.5"}}, false},
		{"numbers unsigned zero decrement skipped", NumbersDecrementer, "func F(a uint8) uint8 { return a + 0 }", nil, false},
		{"numbers uint8 overflow skipped", NumbersIncrementer, "func F(a uint8) uint8 { return a & 255 }", nil, false},
		{"numbers duration", NumbersIncrementer, "func F() time.Duration { return 5 * time.Second }", [][]string{{"5", "6"}}, false},
		{"numbers map key skipped", NumbersIncrementer, "func F() map[int]int { return map[int]int{3: 4} }", [][]string{{"4", "5"}}, false},
		{"numbers array length skipped", NumbersIncrementer, "func F() int { var a [4]int; return len(a) }", nil, false},
	})
}

func TestGorgonClasses(t *testing.T) {
	runCases(t, []opCase{
		{"return zero single", ReturnZero, "func F(a int) int { return a + 1 }", [][]string{{"a + 1", "func() int { var vxauditZero int; return vxauditZero }()"}}, false},
		{"return zero per result", ReturnZero, "func F(a int) (int, error) { return a, errors.New(\"x\") }", [][]string{{"a,", "func() int { var vxauditZero int; return vxauditZero }(),"}, {"errors.New(\"x\")", "func() error { var vxauditZero error; return vxauditZero }()"}}, false},
		{"return zero skips zero literals", ReturnZero, "func F(a int) (int, error) { return a, nil }", [][]string{{"a,", "func() int { var vxauditZero int; return vxauditZero }(),"}}, false},
		{"return zero skips bare return", ReturnZero, "func F() (n int) { return }", nil, false},
		{"defer removal", DeferRemoval, "func F(c chan int) {\n\tdefer close(c)\n}", [][]string{{"defer close(c)", ""}}, false},
		{"call removal", CallRemoval, "func F(c chan int) {\n\tclose(c)\n}", [][]string{{"close(c)", ""}}, false},
		{"error check removal", ErrorCheckRemoval, "func F() error {\n\terr := errors.New(\"x\")\n\tif err != nil {\n\t\treturn err\n\t}\n\treturn nil\n}", [][]string{{"if err != nil {\n\t\treturn err\n\t}", ""}}, true},
		{"error check without return skipped", ErrorCheckRemoval, "func F() int {\n\terr := errors.New(\"x\")\n\tif err != nil {\n\t\terr = nil\n\t}\n\treturn 1\n}", nil, false},
		{"if true", IfTrue, "func F(a int) int {\n\tif a > 1 {\n\t\treturn 2\n\t}\n\treturn a\n}", [][]string{{"a > 1", "true"}}, false},
		{"if false", IfFalse, "func F(a int) int {\n\tif a > 1 {\n\t\treturn 2\n\t}\n\treturn a\n}", [][]string{{"a > 1", "false"}}, false},
		{"switch default removal", SwitchDefaultRemoval, "func F(a int) int {\n\tswitch a {\n\tcase 1:\n\t\ta = 2\n\tdefault:\n\t\ta = 3\n\t}\n\treturn a\n}", [][]string{{"a = 3", ""}}, false},
		{"case swap tagged", CaseSwap, "func F(a int) int {\n\tswitch a {\n\tcase 1:\n\t\treturn 10\n\tcase 2:\n\t\treturn 20\n\t}\n\treturn 0\n}", [][]string{{"case 1:\n\t\treturn 10\n\tcase 2:", "case 2:\n\t\treturn 10\n\tcase 1:"}}, false},
		{"goroutine removal", GoroutineRemoval, "func F(c chan int) {\n\tgo close(c)\n}", [][]string{{"go close(c)", "close(c)"}}, false},
		{"panic removal", PanicRemoval, "func F(a int) int {\n\tif a < 0 {\n\t\tpanic(\"neg\")\n\t}\n\treturn a\n}", [][]string{{"panic(\"neg\")", ""}}, false},
		{"constant int", ConstReplacement, "func F() int { return 7 }", [][]string{{"7", "0"}, {"7", "1"}, {"7", "-1"}}, false},
		{"constant string", ConstReplacement, "func F() string { return \"abc\" }", [][]string{{"\"abc\"", "\"\""}}, false},
		{"constant uint skips negative", ConstReplacement, "func F() uint { return 7 }", [][]string{{"7", "0"}, {"7", "1"}}, false},
		{"early return removal", EarlyReturnRemoval, "func F(a int) int {\n\tif a < 0 {\n\t\treturn 5\n\t}\n\treturn a\n}", [][]string{{"return 5", ""}}, false},
		{"early return removal skips tail", EarlyReturnRemoval, "func F(a int) int {\n\tif a < 0 {\n\t\treturn 5\n\t} else {\n\t\treturn a\n\t}\n}", nil, false},
	})
}

func TestRemainingGorgonClasses(t *testing.T) {
	runCases(t, []opCase{
		{"variable replacement", VariableReplacement, "func F(a, b int) int { return a + 1 }", [][]string{{"a +", "b +"}}, false},
		{"variable replacement skips lhs and calls", VariableReplacement, "func F(a, b int) int { a = b; return b }", [][]string{{"= b", "= a"}, {"return b", "return a"}}, false},
		{"variable replacement in call args", VariableReplacement, "func G(string, string, string) (string, error) { return \"\", nil }\nfunc F(network, raddr, tag string) (string, error) {\n\t_, err := G(network, raddr, tag)\n\treturn \"\", err\n}", [][]string{{"G(network,", "G(raddr,"}, {"G(network, raddr,", "G(network, network,"}, {"raddr, tag)", "raddr, network)"}}, false},
		{"switch default inside a closure with a goto label", SwitchDefaultRemoval, "func F(kind int, g func(int) string) func() string {\n\treturn func() string {\n\t\tvar t string\n\t\tswitch kind {\n\t\tcase 1:\n\t\t\tt = g(1)\n\t\t\tif t == \"\" {\n\t\t\t\tgoto END\n\t\t\t}\n\t\tdefault:\n\t\t\tt = g(2)\n\t\t}\n\tEND:\n\t\tif t == \"x\" {\n\t\t\treturn \"\"\n\t\t}\n\t\treturn t\n\t}\n}", [][]string{{"t = g(2)", ""}}, false},
		{"variable replacement needs another variable", VariableReplacement, "func F(a int) int { return a }", nil, false},
		{"variable replacement type must be identical", VariableReplacement, "func F(a int, s string) int { return a }", nil, false},
		{"nil check removal", NilCheckRemoval, "func F(p *int) int {\n\tif p != nil {\n\t\treturn 1\n\t}\n\treturn 0\n}", [][]string{{"p != nil", "true"}}, false},
		{"nil check removal eq", NilCheckRemoval, "func F(p *int) int {\n\tif p == nil {\n\t\treturn 1\n\t}\n\treturn 0\n}", [][]string{{"p == nil", "true"}}, false},
		{"nil check removal skips err and else", NilCheckRemoval, "func F(err error, p *int) int {\n\tif err != nil {\n\t\treturn 1\n\t}\n\tif p != nil {\n\t\treturn 2\n\t} else {\n\t\treturn 3\n\t}\n}", nil, false},
		{"loop body removal", LoopBodyRemoval, "func F(n int) int {\n\tt := 0\n\tfor i := 0; i < n; i++ {\n\t\tt += i\n\t}\n\treturn t\n}", [][]string{{"t += i", ""}}, true},
		{"loop body removal range", LoopBodyRemoval, "func F(a []int) int {\n\tt := 0\n\tfor _, v := range a {\n\t\tt += v\n\t}\n\treturn t\n}", [][]string{{"t += v", ""}}, true},
		{"loop body removal skips while loops", LoopBodyRemoval, "func F(n int) int {\n\tfor n > 0 {\n\t\tn--\n\t}\n\treturn n\n}", nil, false},
		{"loop break first", LoopBreakFirst, "func F(a []int) int {\n\tt := 0\n\tfor _, v := range a {\n\t\tt += v\n\t}\n\treturn t\n}", [][]string{{"t += v\n\t}", "t += v\n\tbreak;}"}}, false},
		{"loop break first skips a body that already leaves", LoopBreakFirst, "func F(a []int) int {\n\tfor _, v := range a {\n\t\treturn v\n\t}\n\treturn 0\n}", nil, false},
	})
}

func TestConstantArithmeticIsMutated(t *testing.T) {
	runCases(t, []opCase{
		{"typed constant product", Arith, "func F() time.Duration { return 30 * time.Second }", [][]string{{"30 * time.Second", "30 / time.Second"}}, false},
		{"untyped constant sum", Arith, "func F() int { return 10 + 3 }", [][]string{{"10 + 3", "10 - 3"}}, false},
		{"constant in a call argument", Arith, "func F(d time.Duration) time.Duration { return d.Truncate(time.Millisecond * 10) }", [][]string{{"time.Millisecond * 10", "time.Millisecond / 10"}}, false},
	})
}

func TestEverythingSchemataCompiles(t *testing.T) {
	src := opsPrelude + `type box struct{ n int }

func (b *box) add(a, c int) (int, error) {
	if a < 0 {
		return 0, errors.New("neg")
	}
	b.n += a - c + (+c)
	if err := b.check(); err != nil {
		return 0, err
	}
	for i := 0; i < a; i++ {
		b.n++
		if i&1 == 0 && c != 0 {
			continue
		}
		go func() { b.n -= -i }()
	}
	switch c {
	case 1:
		b.n = 2
	case 2:
		b.n = 3
	default:
		b.n = 4
	}
	defer func() { b.n <<= 1 }()
	if b != nil {
		b.n++
	}
	if b.n > 100 {
		b.n = 100
	} else {
		panic("unreachable")
	}
	return b.n, nil
}

func (b *box) check() error { return nil }

var hook = func(d time.Duration) time.Duration {
	if d > 5*time.Second {
		return d - 1
	}
	return d * 2
}
`
	fset, imp := realImporter()
	typed, err := TypeCheckWith(fset, imp, "demo", map[string][]byte{"demo.go": []byte(src)})
	if err != nil || len(typed.Errs) > 0 {
		t.Fatalf("fixture: %v %v", err, typed.Errs)
	}
	var sites []Site
	for _, decl := range typed.Files["demo.go"].Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Body != nil && fn.Name.Name == "add" {
			found, _ := Collect(typed.Fset, []byte(src), fn.Body, Config{Ops: Everything(), Typed: typed, File: "demo.go", Signature: fn.Type})
			sites = append(sites, found...)
		}
	}
	if len(sites) < 40 {
		t.Fatalf("only %d sites", len(sites))
	}
	if errs := typeErrors(t, schemata(src, sites)); len(errs) > 0 {
		t.Fatalf("schemata form does not compile: %v\n%s", errs, schemata(src, sites))
	}
	seen := map[string]bool{}
	for _, s := range sites {
		seen[s.Operator] = true
	}
	for _, op := range operatorOrder[classicOperators:] {
		if !seen[op] && op != CallRemoval && op != ArithFlip && op != BinaryMath {
			t.Errorf("operator %s produced no site on the combined fixture", op)
		}
	}
}

func TestFileModeLiteralsAreNeverMutated(t *testing.T) {
	src := "package demo\n\nimport \"os\"\n\nfunc vxauditMutant() int { return 0 }\n\nfunc F(dir string) error {\n\tvar mode os.FileMode = 0o750\n\treturn os.Chmod(dir, mode)\n}\n"
	if got := collectOps(t, src, ConstReplacement, NumbersIncrementer, NumbersDecrementer); len(got) != 0 {
		t.Fatalf("file mode literal mutated: %+v", got)
	}
}

func TestGorgonClassesReportTheLineOfTheirAnchor(t *testing.T) {
	src := opsPrelude + "func F(a []int, k int) int {\n\tt := 0\n\tfor _, v := range a {\n\t\tt += v\n\t}\n\tswitch k {\n\tcase 1:\n\t\tt++\n\tdefault:\n\t\tt--\n\t}\n\treturn t\n}\n"
	line := func(text string) int {
		return strings.Count(src[:strings.Index(src, text)], "\n") + 1
	}
	want := map[string]int{LoopBreakFirst: line("for _, v"), LoopBodyRemoval: line("for _, v"), SwitchDefaultRemoval: line("default:")}
	for op, ln := range want {
		sites := collectOps(t, src, op)
		if len(sites) != 1 || sites[0].Line != ln {
			t.Errorf("%s: sites %+v, want one at line %d", op, sites, ln)
		}
	}
}

func TestIncDecFlipClass(t *testing.T) {
	runCases(t, []opCase{
		{"increment statement", IncDec, "func F(a int) int {\n\ta++\n\treturn a\n}", [][]string{{"a++", "a--"}}, false},
		{"decrement statement", IncDec, "func F(a int) int {\n\ta--\n\treturn a\n}", [][]string{{"a--", "a++"}}, false},
		{"for post statement", IncDec, "func F(n int) int {\n\tt := 0\n\tfor i := 0; i < n; i++ {\n\t\tt += i\n\t}\n\treturn t\n}", [][]string{{"i++", "i--"}}, false},
		{"field increment in a loop body", IncDec, "type box struct{ n int }\n\nfunc (b *box) F(n int) {\n\tfor range n {\n\t\tb.n++\n\t}\n}", [][]string{{"b.n++", "b.n--"}}, false},
	})
}

func TestTypesThatFailedToResolveAreNeverSpelled(t *testing.T) {
	src := opsPrelude + `type box struct{ n int }

func use(p *box, v any) {}

func F(b *box) {
	first := b.Missing()
	second := b.Missing()
	use(b, first)
	use(b, second)
}
`
	fset, imp := realImporter()
	typed, err := TypeCheckWith(fset, imp, "demo", map[string][]byte{"demo.go": []byte(src)})
	if err != nil {
		t.Fatal(err)
	}
	if len(typed.Errs) == 0 {
		t.Fatal("fixture must have a type error")
	}
	var sites []Site
	for _, decl := range typed.Files["demo.go"].Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Body != nil && fn.Name.Name == "F" {
			found, _ := Collect(typed.Fset, []byte(src), fn.Body, Config{Ops: Everything(), Typed: typed, File: "demo.go", Signature: fn.Type})
			sites = append(sites, found...)
		}
	}
	for _, s := range sites {
		if strings.Contains(s.Replacement, "invalid type") {
			t.Errorf("%s site spells an unresolved type: %q", s.Operator, s.Replacement)
		}
		for _, e := range s.Real {
			if strings.Contains(e.Text, "invalid type") {
				t.Errorf("%s edit spells an unresolved type: %q", s.Operator, e.Text)
			}
		}
		if strings.Contains(schemata(src, []Site{s}), "invalid type") {
			t.Errorf("%s schemata spells an unresolved type", s.Operator)
		}
	}
}

func TestConstNumbersMutatesUntypedAndArrayLiteralsThatSwitchableFormCannot(t *testing.T) {
	src := "package demo\n\nvar table = [3]byte{255, 0, 7}\n\nconst limit = 9\n\nfunc F() int { return 4 }\n"
	fset, imp := realImporter()
	typed, err := TypeCheckWith(fset, imp, "demo", map[string][]byte{"demo.go": []byte(src)})
	if err != nil || len(typed.Errs) > 0 {
		t.Fatalf("fixture: %v %v", err, typed.Errs)
	}
	sites := ConstNumbers(typed.Fset, []byte(src), typed.Files["demo.go"], "demo.go", typed, OpSet{NumbersIncrementer: true, NumbersDecrementer: true})
	got := map[string]int{}
	for _, s := range sites {
		got[s.Original+s.Operator]++
	}
	for _, want := range []string{"9" + NumbersIncrementer, "9" + NumbersDecrementer, "0" + NumbersDecrementer, "255" + NumbersIncrementer} {
		if got[want] != 1 {
			t.Errorf("missing %s in %v", want, got)
		}
	}
	if got["4"+NumbersIncrementer] != 0 {
		t.Errorf("function body literal listed twice: %v", got)
	}
}
