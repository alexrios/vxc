package typed

import (
	"bytes"
	"crypto/sha256"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/versatile-sh/vxc/kit/cache"
)

type demandUnit struct {
	names []string
	recv  string
	body  bool
	uses  []string
}

type demandScan struct {
	seeds []string
	units []demandUnit
}

func (n *node) strippable() bool {
	return n.mode == modeFacts && n.declared() && len(n.pkg.CgoFiles) == 0
}

func (n *node) depSource() bool {
	return !n.root && n.pkg.DepOnly && n.pkg.Module != nil && !n.pkg.Standard
}

func (n *node) declared() bool { return n.immutable() || n.depSource() }

func (g *graph) planDemand(workers int) {
	need := false
	for _, n := range g.nodes {
		if n.strippable() {
			need = true
			break
		}
	}
	if !need {
		return
	}
	plan, planKey, planned := g.demandPlan()
	if planned {
		if want, kept, ok := decodePlan(plan, g.nodes); ok {
			for i, n := range g.nodes {
				if n.strippable() {
					n.kept = kept[i]
				}
			}
			g.want = want
			return
		}
	}
	scans := make([]demandScan, len(g.nodes))
	ok := make([]bool, len(g.nodes))
	next := make(chan int)
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for i := range next {
				scans[i], ok[i] = g.nodes[i].scan()
			}
		})
	}
	for i := range g.nodes {
		next <- i
	}
	close(next)
	wg.Wait()
	if slices.Contains(ok, false) {
		return
	}
	want := demanded(scans)
	for i, n := range g.nodes {
		if n.strippable() {
			n.kept = keptKey(scans[i].units, want)
		}
	}
	g.want = &wantSet{m: want}
	if planned {
		if raw, err := encodePlan(g.want, g.nodes); err == nil {
			_ = g.opts.Store.Put(planKey, raw)
		}
	}
}

func demanded(scans []demandScan) map[string]bool {
	byName := map[string][]*demandUnit{}
	for i := range scans {
		for j := range scans[i].units {
			u := &scans[i].units[j]
			for _, name := range u.names {
				byName[name] = append(byName[name], u)
			}
			if u.recv != "" {
				byName[u.recv] = append(byName[u.recv], u)
			}
		}
	}
	want := map[string]bool{}
	var work []string
	add := func(s string) {
		if !want[s] {
			want[s] = true
			work = append(work, s)
		}
	}
	for _, s := range []string{"init", "main", "_"} {
		add(s)
	}
	for i := range scans {
		for _, s := range scans[i].seeds {
			add(s)
		}
	}
	done := map[*demandUnit]bool{}
	for len(work) > 0 {
		s := work[len(work)-1]
		work = work[:len(work)-1]
		for _, u := range byName[s] {
			if done[u] || u.recv != "" && (!want[u.recv] || !want[u.names[0]]) {
				continue
			}
			done[u] = true
			for _, x := range u.uses {
				add(x)
			}
		}
	}
	return want
}

func keep(want map[string]bool, name, recv string) bool {
	return want[name] && (recv == "" || want[recv])
}

func keptKey(units []demandUnit, want map[string]bool) cache.Key {
	var kept []string
	for _, u := range units {
		if u.body && keep(want, u.names[0], u.recv) {
			kept = append(kept, u.recv+"."+u.names[0])
		}
	}
	slices.Sort(kept)
	var b bytes.Buffer
	write(&b, "kept")
	write(&b, slices.Compact(kept)...)
	return sha256.Sum256(b.Bytes())
}

func (n *node) scanKey() (cache.Key, bool) {
	var b bytes.Buffer
	files := n.files()
	write(&b, schema, "demand-printf", n.pkg.ID, n.pkg.Dir, n.goVersion())
	switch {
	case n.immutable():
		if m := n.pkg.Module; m != nil {
			write(&b, m.Path, m.Version)
		}
		write(&b, files...)
	case len(n.pkg.Sums) == len(files):
		if n.depSource() {
			write(&b, "units")
		}
		for i, f := range files {
			write(&b, f, string(n.pkg.Sums[i][:]))
		}
	default:
		return cache.Key{}, false
	}
	return sha256.Sum256(b.Bytes()), true
}

func (n *node) scan() (demandScan, bool) {
	s := n.store()
	k, keyed := n.scanKey()
	if s != nil && keyed {
		if raw, ok, err := s.Get(k); err == nil && ok {
			if sc, ok := decodeScan(raw); ok {
				return sc, true
			}
		}
	}
	sc, ok := n.fastScan()
	if ok && s != nil && keyed {
		if raw, err := sc.encode(); err == nil {
			_ = s.Put(k, raw)
		}
	}
	return sc, ok
}

func (n *node) parseScan() (demandScan, bool) {
	var s demandScan
	var extra printfDemand
	fset := token.NewFileSet()
	seeds := map[string]bool{}
	for _, name := range n.files() {
		f, err := parser.ParseFile(fset, name, nil, parser.SkipObjectResolution)
		if err != nil {
			return demandScan{}, false
		}
		if !n.declared() {
			ast.Inspect(f, func(x ast.Node) bool {
				if id, ok := x.(*ast.Ident); ok {
					seeds[id.Name] = true
				}
				return true
			})
			continue
		}
		s.units = append(s.units, declUnits(f, &extra)...)
		src, err := n.readSource(name)
		if err != nil {
			return demandScan{}, false
		}
		extra.openedBy(n, src)
		extra.astMethods(f)
	}
	s.units = extra.units(s.units)
	s.seeds = slices.Sorted(func(yield func(string) bool) {
		for k := range seeds {
			if !yield(k) {
				return
			}
		}
	})
	return s, true
}

func declUnits(f *ast.File, extra *printfDemand) []demandUnit {
	var out []demandUnit
	add := func(u demandUnit, nodes ...ast.Node) {
		out = append(out, u)
		extra.astTargets(u, nodes...)
	}
	for _, d := range f.Decls {
		switch v := d.(type) {
		case *ast.FuncDecl:
			add(demandUnit{names: []string{v.Name.Name}, recv: recvName(v), body: v.Body != nil && !generic(v), uses: identNames(v)}, v)
		case *ast.GenDecl:
			for _, spec := range v.Specs {
				switch sp := spec.(type) {
				case *ast.TypeSpec:
					var nodes []ast.Node
					if sp.TypeParams != nil {
						nodes = append(nodes, sp.TypeParams)
					}
					nodes = append(nodes, sp.Type)
					add(demandUnit{names: []string{sp.Name.Name}, uses: identNames(nodes...)}, nodes...)
				case *ast.ValueSpec:
					names := make([]string, len(sp.Names))
					for i, id := range sp.Names {
						names[i] = id.Name
					}
					var nodes []ast.Node
					if sp.Type != nil {
						nodes = append(nodes, sp.Type)
					}
					for _, e := range sp.Values {
						nodes = append(nodes, e)
					}
					add(demandUnit{names: names, uses: identNames(nodes...)}, nodes...)
				}
			}
		}
	}
	return out
}

func identNames(nodes ...ast.Node) []string {
	seen := map[string]bool{}
	for _, n := range nodes {
		ast.Inspect(n, func(x ast.Node) bool {
			if id, ok := x.(*ast.Ident); ok {
				seen[id.Name] = true
			}
			return true
		})
	}
	out := make([]string, 0, len(seen))
	for k := range seen {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func generic(fd *ast.FuncDecl) bool {
	if fd.Type.TypeParams != nil {
		return true
	}
	if fd.Recv == nil || len(fd.Recv.List) == 0 {
		return false
	}
	t := fd.Recv.List[0].Type
	for {
		switch v := t.(type) {
		case *ast.StarExpr:
			t = v.X
		case *ast.ParenExpr:
			t = v.X
		case *ast.IndexExpr, *ast.IndexListExpr:
			return true
		default:
			return false
		}
	}
}

func recvName(fd *ast.FuncDecl) string {
	if fd.Recv == nil || len(fd.Recv.List) == 0 {
		return ""
	}
	t := fd.Recv.List[0].Type
	for {
		switch v := t.(type) {
		case *ast.StarExpr:
			t = v.X
		case *ast.ParenExpr:
			t = v.X
		case *ast.IndexExpr:
			t = v.X
		case *ast.IndexListExpr:
			t = v.X
		case *ast.Ident:
			return v.Name
		default:
			return ""
		}
	}
}

func (n *node) stripBodies(files []*ast.File) int {
	if n.g.want == nil || !n.strippable() {
		return 0
	}
	want := n.g.want.set()
	dropped := 0
	for _, f := range files {
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil || generic(fd) || keep(want, fd.Name.Name, recvName(fd)) {
				continue
			}
			fd.Body = nil
			dropped++
		}
	}
	return dropped
}

func unusedImport(msg string) bool {
	return strings.Contains(msg, "imported") && strings.HasSuffix(msg, "and not used")
}

func (s demandScan) encode() ([]byte, error) {
	e := &encoder{}
	strs := func(v []string) {
		e.num(len(v))
		for _, x := range v {
			e.str(x)
		}
	}
	strs(s.seeds)
	e.num(len(s.units))
	for _, u := range s.units {
		strs(u.names)
		e.str(u.recv)
		body := 0
		if u.body {
			body = 1
		}
		e.num(body)
		strs(u.uses)
	}
	return e.bytes()
}

func decodeScan(raw []byte) (demandScan, bool) {
	d := &decoder{b: raw}
	strs := func() []string {
		n := d.num()
		if d.bad || n > len(d.b) {
			d.bad = true
			return nil
		}
		v := make([]string, n)
		for i := range v {
			v[i] = d.str()
		}
		return v
	}
	var s demandScan
	s.seeds = strs()
	n := d.num()
	if d.bad || n > len(d.b) {
		return demandScan{}, false
	}
	s.units = make([]demandUnit, n)
	for i := range s.units {
		u := &s.units[i]
		u.names = strs()
		u.recv = d.str()
		u.body = d.num() == 1
		u.uses = strs()
		if len(u.names) == 0 {
			d.bad = true
		}
	}
	return s, !d.bad && len(d.b) == 0
}

func (g *graph) demandPlan() ([]byte, cache.Key, bool) {
	if g.opts.Store == nil {
		return nil, cache.Key{}, false
	}
	var b bytes.Buffer
	write(&b, schema, "demandplan")
	for _, n := range g.nodes {
		k, keyed := n.scanKey()
		if !keyed {
			return nil, cache.Key{}, false
		}
		flag := "-"
		if n.strippable() {
			flag = "s"
		}
		write(&b, flag, string(k[:]))
	}
	key := sha256.Sum256(b.Bytes())
	raw, ok, err := g.opts.Store.Get(key)
	if err != nil || !ok {
		raw = nil
	}
	return raw, key, true
}

func encodePlan(want *wantSet, nodes []*node) ([]byte, error) {
	names := slices.Sorted(maps.Keys(want.set()))
	e := &encoder{}
	for _, n := range nodes {
		if n.strippable() {
			e.b = append(e.b, n.kept[:]...)
		}
	}
	e.num(len(names))
	for _, name := range names {
		e.str(name)
	}
	return e.bytes()
}

func decodePlan(raw []byte, nodes []*node) (*wantSet, []cache.Key, bool) {
	if raw == nil {
		return nil, nil, false
	}
	d := &decoder{b: raw}
	kept := make([]cache.Key, len(nodes))
	for i, n := range nodes {
		if n.strippable() {
			kept[i] = d.key()
		}
	}
	count := d.num()
	if d.bad || count > len(d.b) {
		return nil, nil, false
	}
	probe := &decoder{b: d.b}
	for range count {
		probe.bytes(probe.num())
	}
	if probe.bad || len(probe.b) != 0 {
		return nil, nil, false
	}
	return &wantSet{body: string(d.b), count: count}, kept, true
}

type wantSet struct {
	once  sync.Once
	m     map[string]bool
	body  string
	count int
}

func (w *wantSet) set() map[string]bool {
	if w == nil {
		return nil
	}
	w.once.Do(func() {
		if w.m != nil {
			return
		}
		w.m = make(map[string]bool, w.count)
		d := &decoder{b: []byte(w.body)}
		for range w.count {
			n := d.num()
			off := len(w.body) - len(d.b)
			if d.bytes(n) == nil && n > 0 {
				return
			}
			w.m[w.body[off:off+n]] = true
		}
	})
	return w.m
}
