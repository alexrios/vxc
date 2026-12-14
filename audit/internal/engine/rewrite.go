package engine

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/printer"
	"go/token"
	"sort"
	"strconv"
	"strings"
)

// MutantEnv selects the active mutant in a schemata binary; MutantFileName is the file that reads it.
const (
	MutantEnv      = "VXAUDIT_MUTANT"
	MutantFileName = "zz_vxaudit_mutant.go"
)

// Edit wraps src[Start:End] with the text Wrap returns; edits that nest inside it are rendered first and passed as inner.
type Edit struct {
	Start, End int
	Rank       int
	ID         int
	Wrap       func(id int, inner string) string
}

// MaxMutantStack is the goroutine stack limit, in bytes, of a mutated test binary; runaway recursion dies far below the memory cap.
const MaxMutantStack = 64 << 20

// StackEnv set to 0 in the environment of a test binary keeps the default goroutine stack limit.
const StackEnv = "VXAUDIT_MAXSTACK"

// StackOverflowMarker is the text of the fatal error a bounded binary prints when the stack limit is exceeded.
var StackOverflowMarker = "goroutine stack exceeds " + strconv.Itoa(MaxMutantStack) + "-byte limit"

// StackBoundFileName is the file the stack limit lives in for builds that carry no MutantFileName.
const StackBoundFileName = "zz_vxaudit_stack.go"

// MutantFileSource returns the file that reads MutantEnv into the vxauditMutant function the rewritten code calls and bounds the stack of a mutated run.
func MutantFileSource(pkgName string) []byte {
	return []byte("package " + pkgName + `

import (
	"os"
	"runtime/debug"
	"strconv"
)

var vxauditMutantID, _ = strconv.Atoi(os.Getenv("` + MutantEnv + `"))

func vxauditMutant() int { return vxauditMutantID }

func init() {
	if os.Getenv("` + StackEnv + `") != "0" {
		debug.SetMaxStack(` + strconv.Itoa(MaxMutantStack) + `)
	}
}
`)
}

// StackBoundSource returns a file that bounds the goroutine stack of a test binary built from a real mutated source.
func StackBoundSource(pkgName string) []byte {
	return []byte("package " + pkgName + `

import (
	"os"
	"runtime/debug"
)

func init() {
	if os.Getenv("` + StackEnv + `") != "0" {
		debug.SetMaxStack(` + strconv.Itoa(MaxMutantStack) + `)
	}
}
`)
}

// Span is the output range one edit of a site occupies in rendered source.
type Span struct {
	ID         int
	Start, End int
	Depth      int
	From, To   int
	InStart    int
	InEnd      int
}

func sortEdits(edits []Edit) {
	sort.SliceStable(edits, func(i, j int) bool {
		a, b := edits[i], edits[j]
		switch {
		case a.Start != b.Start:
			return a.Start < b.Start
		case (a.End == a.Start) != (b.End == b.Start):
			return a.End == a.Start
		case a.End != b.End:
			return a.End > b.End
		}
		return a.Rank < b.Rank
	})
}

// ApplyEdits renders src with edits applied, outermost spans first.
func ApplyEdits(src []byte, edits []Edit) []byte {
	out, _ := ApplyEditsSpans(src, edits)
	return out
}

// ApplyEditsSpans is ApplyEdits that also reports where in the output each edit landed.
func ApplyEditsSpans(src []byte, edits []Edit) ([]byte, []Span) {
	sortEdits(edits)
	text, spans := render(src, 0, len(src), edits)
	return []byte(text), spans
}

func render(src []byte, lo, hi int, edits []Edit) (string, []Span) {
	var out strings.Builder
	var spans []Span
	cur := lo
	for i := 0; i < len(edits); {
		top := edits[i]
		j := i + 1
		for j < len(edits) && edits[j].Start < top.End {
			j++
		}
		out.Write(src[cur:top.Start])
		inner, nested := render(src, top.Start, top.End, edits[i+1:j])
		wrapped := top.Wrap(top.ID, inner)
		base := out.Len()
		out.WriteString(wrapped)
		self := Span{ID: top.ID, Start: base, End: base + len(wrapped), From: top.Start, To: top.End, InStart: -1, InEnd: -1}
		at := strings.Index(wrapped, inner)
		if at >= 0 {
			self.InStart, self.InEnd = base+at, base+at+len(inner)
		}
		spans = append(spans, self)
		if at >= 0 {
			for _, sp := range nested {
				sp.Start, sp.End, sp.Depth = base+at+sp.Start, base+at+sp.End, sp.Depth+1
				if sp.InStart >= 0 {
					sp.InStart, sp.InEnd = base+at+sp.InStart, base+at+sp.InEnd
				}
				spans = append(spans, sp)
			}
		}
		cur = top.End
		i = j
	}
	out.Write(src[cur:hi])
	return out.String(), spans
}

// ExtremeEdit returns the edit that makes fn return its zero values when mutant id is selected.
func ExtremeEdit(fset *token.FileSet, fn *ast.FuncDecl, id int) (Edit, bool) {
	zero, ok := ZeroReturn(fset, fn)
	if !ok {
		return Edit{}, false
	}
	offset := fset.Position(fn.Body.Lbrace).Offset + 1
	text := fmt.Sprintf("if vxauditMutant() == %d { %s };", id, zero)
	return Edit{Start: offset, End: offset, ID: id, Wrap: func(int, string) string { return text }}, true
}

// FindFunc returns the function of file named name as FuncName spells it, or nil.
func FindFunc(fset *token.FileSet, file *ast.File, name string) *ast.FuncDecl {
	for _, decl := range file.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Body != nil && FuncName(fset, fn) == name {
			return fn
		}
	}
	return nil
}

// ZeroReturn returns a statement that returns the zero value of every result of fn, unless a parameter shadows a name it needs.
func ZeroReturn(fset *token.FileSet, fn *ast.FuncDecl) (string, bool) {
	ft := fn.Type
	if ft.Results == nil || len(ft.Results.List) == 0 || len(ft.Results.List[0].Names) > 0 {
		return "return", true
	}
	scope := paramNames(fn)
	texts := make([]string, 0, len(ft.Results.List))
	for _, field := range ft.Results.List {
		typ, ok := PrintExpr(fset, field.Type)
		if !ok || shadowed(field.Type, scope) {
			return "", false
		}
		texts = append(texts, typ)
	}
	if scope["new"] {
		return declaredZeros(texts), true
	}
	zeros := make([]string, len(texts))
	for i, typ := range texts {
		zeros[i] = "*new(" + typ + ")"
	}
	return "return " + strings.Join(zeros, ", "), true
}

func declaredZeros(texts []string) string {
	decls := make([]string, len(texts))
	names := make([]string, len(texts))
	for i, typ := range texts {
		names[i] = "vxauditZero" + strconv.Itoa(i)
		decls[i] = names[i] + " " + typ
	}
	return "var (" + strings.Join(decls, "; ") + "); return " + strings.Join(names, ", ")
}

func paramNames(fn *ast.FuncDecl) map[string]bool {
	names := map[string]bool{}
	for _, list := range []*ast.FieldList{fn.Recv, fn.Type.Params} {
		if list == nil {
			continue
		}
		for _, field := range list.List {
			for _, n := range field.Names {
				names[n.Name] = true
			}
		}
	}
	return names
}

func shadowed(typ ast.Expr, params map[string]bool) bool {
	found := false
	ast.Inspect(typ, func(n ast.Node) bool {
		switch v := n.(type) {
		case *ast.SelectorExpr:
			found = found || shadowed(v.X, params)
			return false
		case *ast.Ident:
			found = found || params[v.Name]
		}
		return !found
	})
	return found
}

// PrintExpr prints expr on one line, reporting false when it spans several.
func PrintExpr(fset *token.FileSet, expr ast.Expr) (string, bool) {
	var buf bytes.Buffer
	if err := printer.Fprint(&buf, fset, expr); err != nil {
		return "", false
	}
	text := buf.String()
	return text, !strings.ContainsAny(text, "\n\r")
}

// FuncName spells a function as Name or (*Recv).Name, the key mutants use to find it again.
func FuncName(fset *token.FileSet, fn *ast.FuncDecl) string {
	if fn.Recv == nil || len(fn.Recv.List) == 0 {
		return fn.Name.Name
	}
	recv, ok := PrintExpr(fset, fn.Recv.List[0].Type)
	if !ok {
		recv = "?"
	}
	if strings.HasPrefix(recv, "*") {
		recv = "(" + recv + ")"
	}
	return recv + "." + fn.Name.Name
}
