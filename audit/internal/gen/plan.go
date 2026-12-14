package gen

import (
	"fmt"
	"go/ast"
	"go/types"
	"strings"

	"github.com/versatile-sh/vxc/audit/internal/engine"
)

const maxCandidates = 300

type slot struct {
	field string
	text  string
	pool  []string
}

type fnPlan struct {
	key      string
	testName string
	call     string
	hasRecv  bool
	slots    []slot
	results  []string
	cands    [][]string
}

func analyze(typed *engine.Typed, fn *ast.FuncDecl) (*fnPlan, string) {
	obj, _ := typed.Info.Defs[fn.Name].(*types.Func)
	if obj == nil || typed.Pkg == nil {
		return nil, "untyped function"
	}
	sig := obj.Type().(*types.Signature)
	if sig.TypeParams().Len() > 0 || sig.RecvTypeParams().Len() > 0 || sig.Variadic() || sig.Results().Len() == 0 {
		return nil, "generic, variadic or without results"
	}
	pl := &pools{typed: typed}
	pl.mine(fn.Body)
	plan := &fnPlan{key: engine.FuncName(typed.Fset, fn)}
	if recv := sig.Recv(); recv != nil {
		if _, ptr := recv.Type().(*types.Pointer); ptr {
			return nil, "pointer receiver"
		}
		if !plan.addSlot(pl, "recv", recv.Type()) {
			return nil, "receiver type is not simple"
		}
		plan.hasRecv = true
	}
	for i := range sig.Params().Len() {
		if !plan.addSlot(pl, fmt.Sprintf("in%d", i), sig.Params().At(i).Type()) {
			return nil, "parameter type is not simple"
		}
	}
	for i := range sig.Results().Len() {
		if _, ok := pl.of(sig.Results().At(i).Type(), 0); !ok {
			return nil, "result type is not simple"
		}
		plan.results = append(plan.results, typeText(sig.Results().At(i).Type()))
	}
	plan.name(fn)
	plan.cands = tuples(plan.slots)
	return plan, ""
}

func (p *fnPlan) addSlot(pl *pools, field string, t types.Type) bool {
	pool, ok := pl.of(t, 0)
	if !ok {
		return false
	}
	p.slots = append(p.slots, slot{field: field, text: typeText(t), pool: pool})
	return true
}

func (p *fnPlan) name(fn *ast.FuncDecl) {
	p.call = fn.Name.Name
	p.testName = "Test" + fn.Name.Name + "_vxaudit"
	if p.hasRecv {
		recv := strings.NewReplacer("*", "", "(", "", ")", "").Replace(strings.SplitN(p.key, ".", 2)[0])
		p.call = "tc.recv." + fn.Name.Name
		p.testName = "Test" + recv + "_" + fn.Name.Name + "_vxaudit"
	}
}

func tuples(slots []slot) [][]string {
	seen := map[string]bool{}
	var out [][]string
	add := func(t []string) {
		key := strings.Join(t, "\x00")
		if !seen[key] && len(out) < maxCandidates {
			seen[key] = true
			out = append(out, append([]string(nil), t...))
		}
	}
	base := make([]string, len(slots))
	for i, s := range slots {
		base[i] = s.pool[0]
	}
	add(base)
	for i, s := range slots {
		for _, v := range s.pool[1:] {
			t := append([]string(nil), base...)
			t[i] = v
			add(t)
		}
	}
	for i := range slots {
		for j := i + 1; j < len(slots); j++ {
			for _, a := range slots[i].pool[:min(len(slots[i].pool), 8)] {
				for _, b := range slots[j].pool[:min(len(slots[j].pool), 8)] {
					t := append([]string(nil), base...)
					t[i], t[j] = a, b
					add(t)
				}
			}
		}
	}
	return out
}
