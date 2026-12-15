package smell

import (
	"bytes"
	"go/ast"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

func oldOriginPlain(name string, fd *ast.FuncDecl) bool {
	defs, ok := 0, true
	ast.Inspect(fd, func(n ast.Node) bool {
		var rhs []ast.Expr
		var idx int
		switch x := n.(type) {
		case *ast.AssignStmt:
			idx = indexOf(x.Lhs, name)
			rhs = pick(x.Rhs, idx, len(x.Lhs))
		case *ast.ValueSpec:
			idx = indexOf(identExprs(x.Names), name)
			rhs = pick(x.Values, idx, len(x.Names))
			if idx >= 0 && len(x.Values) == 0 {
				return ok
			}
		case *ast.RangeStmt:
			if isNamed(x.Key, name) || isNamed(x.Value, name) {
				defs++
				ok = false
			}
			return ok
		case *ast.Field:
			for _, id := range x.Names {
				if id.Name == name {
					defs++
					ok = ok && slices.Contains(fd.Type.Params.List, x)
				}
			}
			return ok
		default:
			return ok
		}
		if idx < 0 {
			return ok
		}
		defs++
		ok = ok && len(rhs) == 1 && oldPlainRHS(rhs[0], fd)
		return ok
	})
	return ok && defs > 0
}

func oldPlainRHS(e ast.Expr, fd *ast.FuncDecl) bool {
	call, ok := ast.Unparen(e).(*ast.CallExpr)
	if !ok {
		return false
	}
	_, _, name := callee(call)
	if name == "" || name == "recover" || isComparer(name) {
		return false
	}
	return slicesAll(call.Args, func(a ast.Expr) bool {
		plain := true
		ast.Inspect(a, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.CallExpr:
				plain = false
			case *ast.Ident:
				plain = plain && !oldCallDerived(x.Name, fd)
			}
			return plain
		})
		return plain
	})
}

func oldCallDerived(name string, fd *ast.FuncDecl) bool {
	found := false
	ast.Inspect(fd, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.AssignStmt:
			found = found || (indexOf(x.Lhs, name) >= 0 && hasCall(x.Rhs))
		case *ast.ValueSpec:
			found = found || (indexOf(identExprs(x.Names), name) >= 0 && hasCall(x.Values))
		}
		return !found
	})
	return found
}

const flows = `package p

import "testing"

func (r *T) flows(t *testing.T, in string, n int) (out error) {
	a, err := f(in)
	a, a = g(), 1
	b := h(a)
	var c, d = f(n)
	var e error
	var g, i int = 1, k(n)
	e = f(in)
	for i, j := range []int{1} {
		_ = i + j
	}
	l := func(m int) (q error) {
		u := m
		s := f(u)
		v := f(b, 2)
		return f(s, v)
	}
	w, y := f(1), 2
	w += f(3)
	equalish := isEqual(a)
	type z struct{ in, x int }
	x := f(in, n)
	err = f((in))
	o := recover()
	return l(w + y + g)
}

func loose() { a := f(); _ = a }
`

func pinFiles(t *testing.T) []string {
	t.Helper()
	fixtures, err := filepath.Glob("testdata/*/*.go")
	if err != nil || len(fixtures) == 0 {
		t.Fatalf("no fixtures: %v", err)
	}
	own, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	extra := filepath.Join(t.TempDir(), "flows_test.go")
	if err := os.WriteFile(extra, []byte(flows), 0o600); err != nil {
		t.Fatal(err)
	}
	return append(append(fixtures, own...), extra)
}

func TestFlowMatchesWalkingTheFunctionPerName(t *testing.T) {
	plain, derived := 0, 0
	for _, path := range pinFiles(t) {
		u := &fileUnit{path: path, rel: path}
		if err := parseUnit(u); err != nil {
			t.Fatal(err)
		}
		for _, d := range u.file.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok {
				continue
			}
			fl := &flow{fd: fd}
			names := map[string]bool{"": true, "absent": true}
			ast.Inspect(fd, func(n ast.Node) bool {
				if id, ok := n.(*ast.Ident); ok {
					names[id.Name] = true
				}
				return true
			})
			for name := range names {
				if got, want := fl.originPlain(name), oldOriginPlain(name, fd); got != want {
					t.Errorf("%s %s: originPlain(%q) = %v, want %v", path, fd.Name.Name, name, got, want)
				} else if got {
					plain++
				}
				if got, want := callDerived(name, fl), oldCallDerived(name, fd); got != want {
					t.Errorf("%s %s: callDerived(%q) = %v, want %v", path, fd.Name.Name, name, got, want)
				} else if got {
					derived++
				}
			}
		}
	}
	if plain == 0 || derived == 0 {
		t.Fatalf("nothing exercised: plain %d, derived %d", plain, derived)
	}
}

func oldSettle(all []*fnInfo) {
	for changed := true; changed; {
		changed = false
		for _, fi := range all {
			fails, eff := fi.ctx.probe(fi.decl)
			if fails && (!fi.asserts || fi.eff != eff) {
				fi.asserts, fi.eff = true, eff
				changed = true
			}
		}
	}
}

const chain = `package p

import "testing"

func top(t *testing.T)   { mid(t); top(t) }
func mid(t *testing.T)   { low(t); (&box{t}).verify(t) }
func low(t *testing.T)   { last(t) }
func last(t *testing.T)  { if err := f(); err != nil { t.Fatal(err) } }
func plain(t *testing.T) { t.Log("x") }
func other(t *testing.T) { plain(t); mocked(t) }
func mocked(t *testing.T) { m := newM(t); m.AssertExpectations(t) }

type box struct{ t *testing.T }

func (b *box) verify(t *testing.T) { b.t.Error("x"); top(t) }
`

func TestSettleMatchesProbingEveryFunctionEveryRound(t *testing.T) {
	extra := filepath.Join(t.TempDir(), "chain_test.go")
	if err := os.WriteFile(extra, []byte(chain), 0o600); err != nil {
		t.Fatal(err)
	}
	asserting := 0
	for _, path := range append(pinFiles(t), extra) {
		u := &fileUnit{path: path, rel: path}
		if err := parseUnit(u); err != nil {
			t.Fatal(err)
		}
		p := newPkgInfo(&fileSet{units: []*fileUnit{u}})
		settled := map[*ast.FuncDecl]fnInfo{}
		for _, fi := range inFileOrder(p, u) {
			settled[fi.decl] = *fi
			fi.asserts, fi.eff = false, effect{}
		}
		oldSettle(inFileOrder(p, u))
		for _, fi := range inFileOrder(p, u) {
			if was := settled[fi.decl]; was.asserts != fi.asserts || was.eff != fi.eff {
				t.Errorf("%s %s: settled %v %+v, want %v %+v", path, fi.decl.Name.Name, was.asserts, was.eff, fi.asserts, fi.eff)
			}
			if fi.asserts {
				asserting++
			}
		}
	}
	if asserting < 6 {
		t.Fatalf("only %d asserting helpers seen", asserting)
	}
}

func inFileOrder(p *pkgInfo, u *fileUnit) []*fnInfo {
	var out []*fnInfo
	for _, d := range u.file.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok {
			continue
		}
		for _, fi := range append(slices.Clone(p.methods[fd.Name.Name]), p.funcs[fd.Name.Name]) {
			if fi != nil && fi.decl == fd {
				out = append(out, fi)
			}
		}
	}
	return out
}

func TestClipMatchesClippingTheString(t *testing.T) {
	old := func(b []byte) string {
		s := string(b)
		if i := strings.IndexByte(s, '\n'); i >= 0 {
			s = s[:i]
		}
		s = strings.TrimSpace(s)
		if len(s) <= maxEvidence {
			return s
		}
		cut := maxEvidence
		for cut > 0 && !utf8.RuneStart(s[cut]) {
			cut--
		}
		return s[:cut]
	}
	for n := range 90 {
		for _, tail := range []string{"", "\n", " \r\nx", " é\n", "日本語", "\xff\x80\x80"} {
			in := append(bytes.Repeat([]byte("a"), n), tail+strings.Repeat("é", n%5)...)
			if got, want := clip(in), old(in); got != want {
				t.Fatalf("clip(%q) = %q, want %q", in, got, want)
			}
		}
	}
}
