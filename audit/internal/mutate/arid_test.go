package mutate

import (
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"testing"

	"github.com/versatile-sh/vxc/audit/internal/engine"
)

func parseFunc(t *testing.T, src string) *ast.FuncDecl {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "arid.go", "package p\n"+src, 0)
	if err != nil {
		t.Fatal(err)
	}
	fn, ok := file.Decls[0].(*ast.FuncDecl)
	if !ok {
		t.Fatalf("%s is not a function", src)
	}
	return fn
}

func TestAridFunc(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want bool
	}{
		{"printf to a logger package", `func Report(n int) { log.Printf("n=%d", n) }`, true},
		{"logger receiver field", `func (s *Server) Report(n int) { s.logger.Info("n", n) }`, true},
		{"camel case logger word", `func Z(zapLogger X) { zapLogger.Info() }`, true},
		{"metrics package", `func Count() { metrics.Inc() }`, true},
		{"prometheus chain", `func Track() { prometheus.NewCounter(opts).Inc() }`, true},
		{"zap sugared chain", `func Zap() { zap.S().Infow("x") }`, true},
		{"deferred span end", `func Close(span Span) { defer span.End() }`, true},
		{"span set attributes", `func Note(span Span) { span.SetAttributes() }`, true},
		{"panic", `func Die(err error) { panic(err) }`, true},
		{"log fatal", `func Fatal(err error) { log.Fatal(err) }`, true},
		{"several logging statements", `func Die() { log.Panicf("x"); panic("y") }`, true},
		{"fprintln stderr", `func Show(n int) { fmt.Fprintln(os.Stderr, n) }`, true},
		{"fprintf stdout", `func Out(n int) { fmt.Fprintf(os.Stdout, "%d", n) }`, true},
		{"println", `func Dump(n int) { fmt.Println(n) }`, true},
		{"error string", `func (e *Err) Error() string { return fmt.Sprintf("code %d", e.code) }`, true},
		{"go string", `func (v Value) GoString() string { return fmt.Sprintf("%#v", v.n) }`, true},
		{"logs and returns a value", `func Both(log Logger, a, b int) int { log.Info("x"); return a + b }`, false},
		{"assignment named log", `func Pick(a, b int) int { log := a + b; return log }`, false},
		{"assignment of a call named log", `func Pick(a int) int { log := compute(a); return log }`, false},
		{"catalog is not a logger", `func Clear(s *Store) { s.catalog.Reset() }`, false},
		{"counter is not a metric", `func Cnt() { counter.Inc() }`, false},
		{"span method without a span", `func Span(s Shape) { s.End() }`, false},
		{"fprint to a buffer", `func Show(buf *bytes.Buffer, n int) { fmt.Fprintln(buf, n) }`, false},
		{"sprintf outside a stringer", `func Label(n int) string { return fmt.Sprintf("%d", n) }`, false},
		{"stringer with computation", `func (b Box) String() string { x := b.n + 1; return fmt.Sprintf("%d", x) }`, false},
		{"stringer returning a field", `func (b Box) String() string { return b.name }`, false},
		{"nested block", `func Guard(n int) { if n > 0 { log.Printf("x") } }`, false},
		{"call of an unknown function", `func Run(a, b int) { process(a < b) }`, false},
		{"logging then assignment", `func Sum(a, b int) { log.Printf("x"); total = a + b }`, false},
		{"empty body", `func Nothing() {}`, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := aridFunc(parseFunc(t, c.src)); got != c.want {
				t.Fatalf("aridFunc = %t, want %t for %s", got, c.want, c.src)
			}
		})
	}
}

func TestSplitWords(t *testing.T) {
	got := splitWords("zapLogger_v2HTTP")
	want := []string{"zap", "logger", "v2", "http"}
	if !slices.Equal(got, want) {
		t.Fatalf("splitWords = %q, want %q", got, want)
	}
}

func classicOperators(t *testing.T) engine.OpSet {
	t.Helper()
	ops, err := engine.ParseOperators("extreme,cond,boundary,arith,logic,incdec")
	if err != nil {
		t.Fatal(err)
	}
	return ops
}

func siteOperators(t *testing.T, src string, arid bool) []string {
	t.Helper()
	full := []byte("package demo\n" + src)
	typed, err := engine.TypeCheck("demo", map[string][]byte{"demo.go": full})
	if err != nil {
		t.Fatal(err)
	}
	rw, err := rewriteSource("example.com/demo", "demo.go", full, 1, rewriteConfig{ops: classicOperators(t), arid: arid, typed: typed})
	if err != nil {
		t.Fatal(err)
	}
	ops := []string{}
	for _, s := range rw.Sites {
		ops = append(ops, s.Operator)
	}
	return ops
}

func TestAridMutantsAreNotGenerated(t *testing.T) {
	cases := []struct {
		name string
		src  string
		on   []string
		off  []string
	}{
		{
			name: "logging function has no mutants",
			src:  `func Report(n int) { log.Printf("n=%d", n < 2) }`,
			on:   []string{},
			off:  []string{"extreme", "cond", "boundary"},
		},
		{
			name: "stringer has no mutants",
			src:  `func (e *Err) Error() string { return fmt.Sprintf("%t", e.code < 2) }`,
			on:   []string{},
			off:  []string{"extreme", "cond", "boundary"},
		},
		{
			name: "panic has no mutants",
			src:  `func Mix(n int) { panic(n < 2) }`,
			on:   []string{},
			off:  []string{"extreme", "cond", "boundary"},
		},
		{
			name: "deferred span end has no mutants",
			src:  `func Close(span Span) { defer span.End() }`,
			on:   []string{},
			off:  []string{"extreme"},
		},
		{
			name: "logging statement inside a computing function keeps the computation",
			src:  `func Logged(a, b int) int { log.Printf("sum"); return a + b }`,
			on:   []string{"extreme", "arith"},
			off:  []string{"extreme", "arith"},
		},
		{
			name: "expression in an arid statement is skipped, the return stays",
			src:  `func Mixed(n int) bool { log.Printf("n=%d", n < 3); return n < 2 }`,
			on:   []string{"extreme", "cond", "boundary"},
			off:  []string{"extreme", "cond", "boundary", "cond", "boundary"},
		},
		{
			name: "arid statement in a branch is skipped, the condition stays",
			src:  `func Guard(n int) { if n > 0 { log.Printf("pos %v", n < 2) } }`,
			on:   []string{"extreme", "cond", "boundary"},
			off:  []string{"extreme", "cond", "boundary", "cond", "boundary"},
		},
		{
			name: "assignment named log is mutated",
			src:  `func Pick(a, b int) int { log := a + b; return log }`,
			on:   []string{"extreme", "arith"},
			off:  []string{"extreme", "arith"},
		},
		{
			name: "sprintf outside a stringer is mutated",
			src:  `func Label(n int) string { return fmt.Sprintf("%d", n) }`,
			on:   []string{"extreme"},
			off:  []string{"extreme"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := siteOperators(t, c.src, true); !slices.Equal(got, c.on) {
				t.Fatalf("arid on: operators %q, want %q", got, c.on)
			}
			if got := siteOperators(t, c.src, false); !slices.Equal(got, c.off) {
				t.Fatalf("arid off: operators %q, want %q", got, c.off)
			}
		})
	}
}
