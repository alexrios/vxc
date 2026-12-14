package gen

import (
	"go/ast"
	"go/constant"
	"go/types"
	"math/big"
	"slices"
	"strconv"
	"strings"

	"github.com/versatile-sh/vxc/audit/internal/engine"
)

const (
	maxMined      = 6
	maxPool       = 14
	maxSliceLen   = 6
	maxStructPool = 10
	maxDepth      = 3
)

type pools struct {
	typed  *engine.Typed
	ints   []*big.Int
	floats []float64
	strs   []string
}

func (p *pools) mine(body ast.Node) {
	seenInt, seenFloat, seenStr := map[string]bool{}, map[float64]bool{}, map[string]bool{}
	ast.Inspect(body, func(n ast.Node) bool {
		e, ok := n.(ast.Expr)
		if !ok {
			return true
		}
		v := p.typed.Info.Types[e].Value
		if v == nil {
			return true
		}
		switch v.Kind() {
		case constant.Int:
			if i, ok := new(big.Int).SetString(v.ExactString(), 10); ok && !seenInt[i.String()] && len(p.ints) < maxMined {
				seenInt[i.String()] = true
				p.ints = append(p.ints, i)
			}
		case constant.Float:
			f, _ := constant.Float64Val(v)
			if !seenFloat[f] && len(p.floats) < maxMined {
				seenFloat[f] = true
				p.floats = append(p.floats, f)
			}
			if iv := constant.ToInt(v); iv.Kind() == constant.Int {
				if i, ok := new(big.Int).SetString(iv.ExactString(), 10); ok && !seenInt[i.String()] && len(p.ints) < maxMined {
					seenInt[i.String()] = true
					p.ints = append(p.ints, i)
				}
			}
		case constant.String:
			s := constant.StringVal(v)
			if !seenStr[s] && len(p.strs) < maxMined && len(s) <= 40 {
				seenStr[s] = true
				p.strs = append(p.strs, s)
			}
		}
		return true
	})
}

func typeText(t types.Type) string {
	return types.TypeString(t, func(*types.Package) string { return "" })
}

func (p *pools) localNamed(t types.Type) bool {
	switch v := t.(type) {
	case *types.Basic:
		return true
	case *types.Named:
		return v.Obj().Pkg() == p.typed.Pkg && v.TypeParams().Len() == 0 && v.TypeArgs().Len() == 0
	}
	return true
}

func (p *pools) of(t types.Type, depth int) ([]string, bool) {
	if depth > maxDepth || t == nil || !p.localNamed(t) {
		return nil, false
	}
	switch u := t.Underlying().(type) {
	case *types.Basic:
		return p.basic(t, u)
	case *types.Slice:
		return p.slice(t, u, depth)
	case *types.Struct:
		return p.structPool(t, u, depth)
	}
	return nil, false
}

func wrapValue(t types.Type, lit string) string {
	switch typeText(t) {
	case "int", "string", "bool", "float64":
		return lit
	}
	return typeText(t) + "(" + lit + ")"
}

type intRange struct{ lo, hi *big.Int }

func rangeOf(kind types.BasicKind) (intRange, bool) {
	signed := func(bits uint) intRange {
		hi := new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), bits-1), big.NewInt(1))
		return intRange{new(big.Int).Neg(new(big.Int).Add(hi, big.NewInt(1))), hi}
	}
	unsigned := func(bits uint) intRange {
		return intRange{big.NewInt(0), new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), bits), big.NewInt(1))}
	}
	switch kind {
	case types.Int, types.Int64:
		return signed(64), true
	case types.Int8:
		return signed(8), true
	case types.Int16:
		return signed(16), true
	case types.Int32:
		return signed(32), true
	case types.Uint, types.Uint64:
		return unsigned(64), true
	case types.Uint8:
		return unsigned(8), true
	case types.Uint16:
		return unsigned(16), true
	case types.Uint32:
		return unsigned(32), true
	}
	return intRange{}, false
}

func (p *pools) basic(t types.Type, b *types.Basic) ([]string, bool) {
	switch {
	case b.Info()&types.IsBoolean != 0:
		return []string{wrapValue(t, "false"), wrapValue(t, "true")}, true
	case b.Info()&types.IsString != 0:
		return p.strings(t), true
	case b.Info()&types.IsInteger != 0:
		r, ok := rangeOf(b.Kind())
		if !ok {
			return nil, false
		}
		return p.integers(t, r), true
	case b.Info()&types.IsFloat != 0 && b.Info()&types.IsComplex == 0:
		return p.floatValues(t), true
	}
	return nil, false
}

func (p *pools) strings(t types.Type) []string {
	vals := []string{"", "a"}
	vals = append(vals, p.strs...)
	for _, n := range p.ints {
		for d := int64(-1); d <= 1; d++ {
			if k := new(big.Int).Add(n, big.NewInt(d)); k.IsInt64() && k.Int64() >= 0 && k.Int64() <= 20 {
				vals = append(vals, strings.Repeat("a", int(k.Int64())))
			}
		}
	}
	vals = append(vals, "ab", " ", "A", "0")
	return literals(t, unique(vals), strconv.Quote)
}

func (p *pools) integers(t types.Type, r intRange) []string {
	cands := []*big.Int{big.NewInt(0)}
	for _, m := range p.ints {
		cands = append(cands, m, new(big.Int).Sub(m, big.NewInt(1)), new(big.Int).Add(m, big.NewInt(1)))
	}
	cands = append(cands, big.NewInt(1), big.NewInt(-1), r.lo, r.hi)
	seen := map[string]bool{}
	var vals []string
	for _, c := range cands {
		if c.Cmp(r.lo) < 0 || c.Cmp(r.hi) > 0 || seen[c.String()] {
			continue
		}
		seen[c.String()] = true
		vals = append(vals, c.String())
	}
	return literals(t, vals, func(s string) string { return s })
}

func (p *pools) floatValues(t types.Type) []string {
	vals := []float64{0}
	for _, f := range p.floats {
		vals = append(vals, f, f-1, f+1)
	}
	vals = append(vals, 1, -1, 0.5)
	var texts []string
	for _, f := range vals {
		texts = append(texts, strconv.FormatFloat(f, 'g', -1, 64))
	}
	return literals(t, unique(texts), func(s string) string { return s })
}

func literals(t types.Type, vals []string, format func(string) string) []string {
	out := make([]string, 0, min(len(vals), maxPool))
	for _, v := range vals {
		out = append(out, wrapValue(t, format(v)))
		if len(out) == maxPool {
			break
		}
	}
	return out
}

func unique(in []string) []string {
	var out []string
	for _, s := range in {
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

func (p *pools) slice(t types.Type, s *types.Slice, depth int) ([]string, bool) {
	elems, ok := p.of(s.Elem(), depth+1)
	if !ok || len(elems) == 0 {
		return nil, false
	}
	text := typeText(t)
	vals := []string{text + "(nil)", text + "{}", text + "{" + elems[0] + "}"}
	if len(elems) > 1 {
		vals = append(vals, text+"{"+elems[1]+"}", text+"{"+elems[0]+", "+elems[1]+"}")
	}
	pick := elems[len(elems)-1]
	if len(elems) > 1 {
		pick = elems[1]
	}
	for _, n := range p.ints {
		for d := int64(-1); d <= 1; d++ {
			if k := new(big.Int).Add(n, big.NewInt(d)); k.IsInt64() && k.Int64() >= 2 && k.Int64() <= maxSliceLen {
				vals = append(vals, text+"{"+strings.TrimSuffix(strings.Repeat(pick+", ", int(k.Int64())), ", ")+"}")
			}
		}
	}
	return unique(vals)[:min(len(unique(vals)), maxPool)], true
}

func (p *pools) structPool(t types.Type, s *types.Struct, depth int) ([]string, bool) {
	text := typeText(t)
	vals := []string{text + "{}"}
	for i := range s.NumFields() {
		f := s.Field(i)
		if f.Embedded() || f.Name() == "_" {
			return nil, false
		}
		fp, ok := p.of(f.Type(), depth+1)
		if !ok {
			return nil, false
		}
		for _, v := range fp[1:min(len(fp), 4)] {
			vals = append(vals, text+"{"+f.Name()+": "+v+"}")
		}
	}
	vals = unique(vals)
	return vals[:min(len(vals), maxStructPool)], true
}
