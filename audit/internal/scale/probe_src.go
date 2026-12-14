package scale

const probeHead = `import (
	vxcontext "context"
	vxjson "encoding/json"
	vxflag "flag"
	vxfmt "fmt"
	vxio "io"
	vxos "os"
	vxbytes "bytes"
	vxreflect "reflect"
	vxruntime "runtime"
	vxsort "sort"
	vxstrconv "strconv"
	vxstrings "strings"
	vxsync "sync"
	vxtesting "testing"
	vxtime "time"
	vxunsafe "unsafe"
)

type vxscaleTarget struct {
	Fn     interface{}
	Params []string
	Scale  []string
	Seed   int
	Count  bool
	Accum  bool
	Recv   bool
	Solo   bool
	Alt    interface{}
	AltName string
	AltSeed int
}

type vxscaleResult struct {
	ID    string      ` + "`json:\"id\"`" + `
	Err   string      ` + "`json:\"err,omitempty\"`" + `
	Seeded bool       ` + "`json:\"seeded,omitempty\"`" + `
	Wide   bool       ` + "`json:\"wide,omitempty\"`" + `
	Stretch bool      ` + "`json:\"stretch,omitempty\"`" + `
	Pair   string     ` + "`json:\"pair,omitempty\"`" + `
	Sizes []int       ` + "`json:\"sizes,omitempty\"`" + `
	Ns    [][]int64   ` + "`json:\"ns,omitempty\"`" + `
	Out   []int       ` + "`json:\"out,omitempty\"`" + `
	Hits  [][]vxscaleHitStat ` + "`json:\"hits,omitempty\"`" + `
}

type vxscaleHitStat struct {
	Site  int ` + "`json:\"site\"`" + `
	Max   int ` + "`json:\"max\"`" + `
	Keys  int ` + "`json:\"keys\"`" + `
	Total int ` + "`json:\"total\"`" + `
}
`

const probeBody = `
var (
	vxscaleMu    vxsync.Mutex
	vxscaleOn    bool
	vxscaleSites = map[int]map[string]int{}
)

func vxscaleHit(id int, args ...interface{}) {
	if !vxscaleOn {
		return
	}
	key := ""
	for _, a := range args {
		key += vxscaleKey(a) + "|"
	}
	vxscaleMu.Lock()
	m := vxscaleSites[id]
	if m == nil {
		m = map[string]int{}
		vxscaleSites[id] = m
	}
	m[key]++
	vxscaleMu.Unlock()
}

func vxscaleKey(a interface{}) string {
	v := vxreflect.ValueOf(a)
	switch v.Kind() {
	case vxreflect.Invalid:
		return "nil"
	case vxreflect.String:
		str := v.String()
		return vxfmt.Sprintf("s%x", *(*[2]uintptr)(vxunsafe.Pointer(&str)))
	case vxreflect.Slice:
		return vxfmt.Sprintf("l%x/%d/%d", v.Pointer(), v.Len(), v.Cap())
	case vxreflect.Map, vxreflect.Ptr, vxreflect.Chan, vxreflect.Func, vxreflect.UnsafePointer:
		return vxfmt.Sprintf("p%x", v.Pointer())
	}
	return vxfmt.Sprint(a)
}

type vxscaleFiller struct {
	n    int
	set  map[string]bool
	own  string
	wide bool
}

var vxscaleWide bool

var vxscaleOnly string

var vxscaleStretch bool

func (f *vxscaleFiller) scaled(name string) bool {
	return f.set["*"] || f.set[name]
}

func (f *vxscaleFiller) fill(t vxreflect.Type, size, val int, top bool, depth int) vxreflect.Value {
	v := vxreflect.New(t).Elem()
	f.set0(v, size, val, top, depth)
	return v
}

func (f *vxscaleFiller) set0(v vxreflect.Value, size, val int, top bool, depth int) {
	t := v.Type()
	switch t.Kind() {
	case vxreflect.Int, vxreflect.Int8, vxreflect.Int16, vxreflect.Int32, vxreflect.Int64:
		v.SetInt(int64(val))
	case vxreflect.Uint, vxreflect.Uint8, vxreflect.Uint16, vxreflect.Uint32, vxreflect.Uint64, vxreflect.Uintptr:
		v.SetUint(uint64(val))
	case vxreflect.Float32, vxreflect.Float64:
		v.SetFloat(float64(val))
	case vxreflect.String:
		if top && size > 8 {
			v.SetString(vxstrings.Repeat("ab cd,ef\n", size/9+1)[:size])
		} else {
			v.SetString("s" + vxstrconv.Itoa(val))
		}
	case vxreflect.Slice:
		s := vxreflect.MakeSlice(t, size, size)
		for i := 0; i < size; i++ {
			f.set0(s.Index(i), 4, i, false, depth+1)
		}
		v.Set(s)
	case vxreflect.Map:
		m := vxreflect.MakeMapWithSize(t, size)
		for i := 0; i < size; i++ {
			m.SetMapIndex(f.fill(t.Key(), 4, i, false, depth+1), f.fill(t.Elem(), 4, i, false, depth+1))
		}
		v.Set(m)
	case vxreflect.Array:
		for i := 0; i < v.Len(); i++ {
			f.set0(v.Index(i), 4, i, false, depth+1)
		}
	case vxreflect.Ptr:
		if depth < 3 {
			p := vxreflect.New(t.Elem())
			f.set0(p.Elem(), size, val, top, depth+1)
			v.Set(p)
		}
	case vxreflect.Struct:
		if t.PkgPath() != f.own || depth > 3 {
			return
		}
		for i := 0; i < t.NumField(); i++ {
			fld := t.Field(i)
			fv := vxreflect.NewAt(fld.Type, vxunsafe.Pointer(v.Field(i).UnsafeAddr())).Elem()
			sz := 4
			if f.scaled(fld.Name) {
				sz = f.n
			}
			f.set0(fv, sz, sz, true, depth+1)
		}
	case vxreflect.Interface:
		switch {
		case t == vxreflect.TypeOf((*vxcontext.Context)(nil)).Elem():
			v.Set(vxreflect.ValueOf(vxcontext.Background()))
		case t == vxreflect.TypeOf((*vxio.Writer)(nil)).Elem():
			v.Set(vxreflect.ValueOf(vxio.Discard))
		case t == vxreflect.TypeOf((*vxio.Reader)(nil)).Elem():
			v.Set(vxreflect.ValueOf(vxstrings.NewReader(vxstrings.Repeat("x", size))))
		}
	}
}

func vxscaleLen(vs []vxreflect.Value) int {
	total := 0
	for _, v := range vs {
		switch v.Kind() {
		case vxreflect.Slice, vxreflect.Map, vxreflect.String, vxreflect.Array:
			total += v.Len()
		}
	}
	return total
}

func vxscaleNames(t vxreflect.Type, depth int, out map[string]bool) {
	if depth > 3 {
		return
	}
	switch t.Kind() {
	case vxreflect.Ptr, vxreflect.Slice, vxreflect.Array:
		vxscaleNames(t.Elem(), depth+1, out)
	case vxreflect.Map:
		vxscaleNames(t.Elem(), depth+1, out)
	case vxreflect.Struct:
		for i := 0; i < t.NumField(); i++ {
			out[t.Field(i).Name] = true
			vxscaleNames(t.Field(i).Type, depth+1, out)
		}
	}
}

func vxscaleSet(tg vxscaleTarget, ft vxreflect.Type) map[string]bool {
	set := map[string]bool{}
	for _, s := range tg.Scale {
		set[s] = true
	}
	known := map[string]bool{}
	for _, p := range tg.Params {
		known[p] = true
	}
	for i := 0; i < ft.NumIn(); i++ {
		vxscaleNames(ft.In(i), 0, known)
	}
	for s := range set {
		if known[s] {
			return set
		}
	}
	set["*"] = true
	return set
}

func vxscaleInvoke(ft vxreflect.Type, fn vxreflect.Value, args []vxreflect.Value) (d vxtime.Duration, out int, err string) {
	defer func() {
		if r := recover(); r != nil {
			err = vxfmt.Sprint("panic: ", r)
		}
	}()
	vxruntime.GC()
	start := vxtime.Now()
	var res []vxreflect.Value
	if ft.IsVariadic() {
		res = fn.CallSlice(args)
	} else {
		res = fn.Call(args)
	}
	d = vxtime.Since(start)
	return d, vxscaleLen(res), ""
}

func vxscaleCall(tg vxscaleTarget, n int) (d vxtime.Duration, out int, err string) {
	ft := vxreflect.TypeOf(tg.Fn)
	fl := &vxscaleFiller{n: n, set: vxscaleSet(tg, ft), own: vxreflect.TypeOf(vxscaleTarget{}).PkgPath()}
	args := make([]vxreflect.Value, ft.NumIn())
	func() {
		defer func() {
			if r := recover(); r != nil {
				err = vxfmt.Sprint("panic: ", r)
			}
		}()
		for i := range args {
			sz := 4
			if i < len(tg.Params) && fl.scaled(tg.Params[i]) {
				sz = n
			}
			args[i] = fl.fill(ft.In(i), sz, sz, true, 0)
		}
	}()
	if err != "" {
		return 0, 0, err
	}
	return vxscaleInvoke(ft, vxreflect.ValueOf(tg.Fn), args)
}

var (
	vxscaleSeeding   = true
	vxscaleSeeded    = map[int]*vxscaleSeedRec{}
	vxscaleSeedCalls = map[int]int{}
	vxscaleSeedAlts  = map[int][]*vxscaleSeedRec{}
	vxscaleBudget    int
	vxscaleTotal     int
)

type vxscaleSeedRec struct {
	vals  []vxreflect.Value
	valid []bool
	size  int
}

func vxscaleStretchStr(s string, n int) string {
	if len(s) >= n {
		return s[:n]
	}
	sep := "\n"
	units := vxstrings.Split(s, sep)
	if len(units) < 3 {
		sep = " "
		units = vxstrings.Split(s, sep)
	}
	if len(units) < 3 {
		sep = ""
		units = vxstrings.Split(s, sep)
	}
	m := len(units) / 2
	unit := units[m]
	if unit == "" {
		return vxscaleRepeat(s, n)
	}
	rest := len(s) - len(unit)
	copies := (n-rest)/(len(unit)+len(sep)) + 1
	mid := make([]string, 0, len(units)+copies)
	mid = append(mid, units[:m]...)
	for i := 0; i < copies; i++ {
		mid = append(mid, unit)
	}
	mid = append(mid, units[m+1:]...)
	return vxstrings.Join(mid, sep)
}

func vxscaleRepeat(s string, n int) string {
	if vxscaleStretch {
		vxscaleStretch = false
		defer func() { vxscaleStretch = true }()
		return vxscaleStretchStr(s, n)
	}
	if s == "" {
		s = "ab cd,ef\n"
	}
	return vxstrings.Repeat(s, n/len(s)+1)[:n]
}

func vxscaleSize(v vxreflect.Value, depth int) int {
	switch v.Kind() {
	case vxreflect.String, vxreflect.Slice, vxreflect.Map, vxreflect.Array:
		return v.Len()
	case vxreflect.Ptr:
		if depth < 2 && !v.IsNil() {
			return vxscaleSize(v.Elem(), depth+1)
		}
	case vxreflect.Struct:
		if depth < 3 {
			total := 0
			for i := 0; i < v.NumField(); i++ {
				total += vxscaleSize(v.Field(i), depth+1)
			}
			return total
		}
	}
	return 0
}

func vxscaleSeed(id int, args ...interface{}) {
	if !vxscaleSeeding {
		return
	}
	vxscaleMu.Lock()
	defer vxscaleMu.Unlock()
	vxscaleSeedCalls[id]++
	if vxscaleSeedCalls[id] > 3000 {
		return
	}
	vals := make([]vxreflect.Value, len(args))
	valid := make([]bool, len(args))
	size := 0
	for i, a := range args {
		if a == nil {
			continue
		}
		vals[i] = vxreflect.ValueOf(a)
		valid[i] = true
		size += vxscaleSize(vals[i], 0)
	}
	calls := vxscaleSeedCalls[id]
	largest := true
	if rec := vxscaleSeeded[id]; rec != nil && size <= rec.size {
		largest = false
	}
	early := calls == 1 || calls == 10
	if (!largest && !early) || size > 200000 {
		return
	}
	defer func() { recover() }()
	vxscaleBudget = 300000
	cp := make([]vxreflect.Value, len(vals))
	seen := map[vxscaleSeenKey]vxreflect.Value{}
	for i := range vals {
		if valid[i] {
			cp[i] = vxscaleCopy(vals[i], seen)
		}
	}
	rec := &vxscaleSeedRec{vals: cp, valid: valid, size: size}
	if largest {
		vxscaleSeeded[id] = rec
	}
	if early {
		vxscaleSeedAlts[id] = append(vxscaleSeedAlts[id], rec)
	}
}

type vxscaleSeenKey struct {
	p uintptr
	t vxreflect.Type
}

func vxscaleAddr(v vxreflect.Value) vxreflect.Value {
	if v.CanAddr() {
		return v
	}
	tmp := vxreflect.New(v.Type()).Elem()
	tmp.Set(v)
	return tmp
}

func vxscaleCopy(v vxreflect.Value, seen map[vxscaleSeenKey]vxreflect.Value) vxreflect.Value {
	vxscaleBudget--
	if vxscaleBudget < 0 {
		panic("seed too large")
	}
	t := v.Type()
	out := vxreflect.New(t).Elem()
	switch t.Kind() {
	case vxreflect.Ptr:
		if v.IsNil() {
			return out
		}
		k := vxscaleSeenKey{v.Pointer(), t}
		if c, ok := seen[k]; ok {
			out.Set(c)
			return out
		}
		p := vxreflect.New(t.Elem())
		seen[k] = p
		p.Elem().Set(vxscaleCopy(v.Elem(), seen))
		out.Set(p)
	case vxreflect.Slice:
		if v.IsNil() {
			return out
		}
		s := vxreflect.MakeSlice(t, v.Len(), v.Len())
		for i := 0; i < v.Len(); i++ {
			s.Index(i).Set(vxscaleCopy(v.Index(i), seen))
		}
		out.Set(s)
	case vxreflect.Array:
		for i := 0; i < v.Len(); i++ {
			out.Index(i).Set(vxscaleCopy(v.Index(i), seen))
		}
	case vxreflect.Map:
		if v.IsNil() {
			return out
		}
		m := vxreflect.MakeMapWithSize(t, v.Len())
		it := v.MapRange()
		for it.Next() {
			m.SetMapIndex(vxscaleCopy(it.Key(), seen), vxscaleCopy(it.Value(), seen))
		}
		out.Set(m)
	case vxreflect.Struct:
		if t.PkgPath() == "sync" && (t.Name() == "Mutex" || t.Name() == "RWMutex") {
			return out
		}
		a := vxscaleAddr(v)
		for i := 0; i < t.NumField(); i++ {
			ft := t.Field(i).Type
			src := vxreflect.NewAt(ft, vxunsafe.Pointer(a.Field(i).UnsafeAddr())).Elem()
			dst := vxreflect.NewAt(ft, vxunsafe.Pointer(out.Field(i).UnsafeAddr())).Elem()
			dst.Set(vxscaleCopy(src, seen))
		}
	case vxreflect.Interface:
		if !v.IsNil() {
			out.Set(vxscaleCopy(v.Elem(), seen))
		}
	default:
		out.Set(v)
	}
	return out
}

func vxscalePerturb(v vxreflect.Value, i int, top bool, depth int) {
	switch v.Kind() {
	case vxreflect.Int, vxreflect.Int8, vxreflect.Int16, vxreflect.Int32, vxreflect.Int64:
		if top {
			v.SetInt(int64(i))
		}
	case vxreflect.String:
		v.SetString(v.String() + "#" + vxstrconv.Itoa(i))
	case vxreflect.Ptr:
		if !v.IsNil() && depth < 3 {
			vxscalePerturb(v.Elem(), i, false, depth+1)
		}
	case vxreflect.Struct:
		if depth < 3 {
			for k := 0; k < v.NumField(); k++ {
				fv := vxreflect.NewAt(v.Field(k).Type(), vxunsafe.Pointer(v.Field(k).UnsafeAddr())).Elem()
				vxscalePerturb(fv, i, false, depth+1)
			}
		}
	}
}

func vxscaleTry(v vxreflect.Value, ok bool) (out vxreflect.Value, done bool) {
	if !ok {
		return out, false
	}
	defer func() {
		if r := recover(); r != nil {
			done = false
		}
	}()
	vxscaleBudget = 2000
	vxscaleTotal--
	if vxscaleTotal < 0 {
		panic("scaled value too large")
	}
	return vxscaleCopy(v, map[vxscaleSeenKey]vxreflect.Value{}), true
}

func (f *vxscaleFiller) scaleVal(v vxreflect.Value, depth int) vxreflect.Value {
	t := v.Type()
	switch t.Kind() {
	case vxreflect.Slice:
		out := vxreflect.MakeSlice(t, f.n, f.n)
		l := v.Len()
		for i := 0; i < f.n; i++ {
			var src vxreflect.Value
			if l > 0 {
				src = v.Index(i % l)
				if vxscaleStretch && f.n > l {
					m := l / 2
					switch {
					case i < m:
						src = v.Index(i)
					case i >= f.n-(l-m-1):
						src = v.Index(l - (f.n - i))
					default:
						src = v.Index(m)
					}
				}
			}
			if e, ok := vxscaleTry(src, l > 0); ok {
				vxscalePerturb(e, i, true, 0)
				out.Index(i).Set(e)
			} else {
				f.set0(out.Index(i), 4, i, false, 1)
			}
		}
		return out
	case vxreflect.Map:
		out := vxreflect.MakeMapWithSize(t, f.n)
		keys := v.MapKeys()
		for i := 0; i < f.n; i++ {
			var ksrc, esrc vxreflect.Value
			if len(keys) > 0 {
				ksrc = keys[i%len(keys)]
				esrc = v.MapIndex(ksrc)
			}
			k, kok := vxscaleTry(ksrc, len(keys) > 0)
			e, eok := vxscaleTry(esrc, len(keys) > 0)
			if kok && eok {
				vxscalePerturb(k, i, true, 0)
				out.SetMapIndex(k, e)
			} else {
				out.SetMapIndex(f.fill(t.Key(), 4, i, false, 1), f.fill(t.Elem(), 4, i, false, 1))
			}
		}
		return out
	case vxreflect.String:
		s := v.String()
		if s == "" {
			s = "ab cd,ef\n"
		}
		if vxscaleStretch {
			return vxreflect.ValueOf(vxscaleStretchStr(s, f.n)).Convert(t)
		}
		return vxreflect.ValueOf(vxstrings.Repeat(s+" ", f.n/(len(s)+1)+1)[:f.n]).Convert(t)
	case vxreflect.Int, vxreflect.Int8, vxreflect.Int16, vxreflect.Int32, vxreflect.Int64:
		out := vxreflect.New(t).Elem()
		out.SetInt(int64(f.n))
		return out
	case vxreflect.Interface:
		if v.IsNil() || v.Elem().Kind() != vxreflect.Ptr {
			return v
		}
		out := vxreflect.New(t).Elem()
		out.Set(f.scaleVal(v.Elem(), depth+1))
		return out
	case vxreflect.Ptr:
		if !v.IsNil() {
			switch t {
			case vxreflect.TypeOf((*vxstrings.Reader)(nil)):
				sf := v.Elem().FieldByName("s")
				s := vxreflect.NewAt(sf.Type(), vxunsafe.Pointer(sf.UnsafeAddr())).Elem().String()
				return vxreflect.ValueOf(vxstrings.NewReader(vxscaleRepeat(s, f.n)))
			case vxreflect.TypeOf((*vxbytes.Reader)(nil)):
				sf := v.Elem().FieldByName("s")
				b := vxreflect.NewAt(sf.Type(), vxunsafe.Pointer(sf.UnsafeAddr())).Elem().Bytes()
				return vxreflect.ValueOf(vxbytes.NewReader([]byte(vxscaleRepeat(string(b), f.n))))
			}
		}
		if !v.IsNil() && depth < 3 {
			v.Elem().Set(f.scaleVal(v.Elem(), depth+1))
		}
		return v
	case vxreflect.Struct:
		if depth > 3 {
			return v
		}
		lens := map[int]bool{}
		for i := 0; i < t.NumField(); i++ {
			fld := t.Field(i)
			if fld.Type.Kind() == vxreflect.Slice && f.set[fld.Name] {
				lens[vxreflect.NewAt(fld.Type, vxunsafe.Pointer(v.Field(i).UnsafeAddr())).Elem().Len()] = true
			}
		}
		for i := 0; i < t.NumField(); i++ {
			fld := t.Field(i)
			fv := vxreflect.NewAt(fld.Type, vxunsafe.Pointer(v.Field(i).UnsafeAddr())).Elem()
			switch fld.Type.Kind() {
			case vxreflect.Ptr, vxreflect.Struct:
				fv.Set(f.scaleVal(fv, depth+1))
			case vxreflect.Slice:
				if vxscaleOnly != "" {
					if fld.Name == vxscaleOnly {
						fv.Set(f.scaleVal(fv, depth+1))
					}
				} else if f.set[fld.Name] || f.wide || (fv.Len() > 0 && lens[fv.Len()]) {
					fv.Set(f.scaleVal(fv, depth+1))
				}
			case vxreflect.Map:
				if vxscaleOnly != "" {
					if fld.Name == vxscaleOnly {
						fv.Set(f.scaleVal(fv, depth+1))
					}
				} else if f.set[fld.Name] || f.wide {
					fv.Set(f.scaleVal(fv, depth+1))
				}
			default:
				if vxscaleOnly != "" {
					if fld.Name == vxscaleOnly {
						fv.Set(f.scaleVal(fv, depth+1))
					}
				} else if f.set[fld.Name] {
					fv.Set(f.scaleVal(fv, depth+1))
				}
			}
		}
		return v
	}
	return v
}

func vxscaleSeededCall(tg vxscaleTarget, n int) (d vxtime.Duration, out int, err string) {
	rec := vxscaleSeeded[tg.Seed]
	if rec == nil {
		return vxscaleCall(tg, n)
	}
	ft := vxreflect.TypeOf(tg.Fn)
	if len(rec.vals) != ft.NumIn() {
		return vxscaleCall(tg, n)
	}
	fl := &vxscaleFiller{n: n, set: vxscaleSet(tg, ft), own: vxreflect.TypeOf(vxscaleTarget{}).PkgPath(), wide: vxscaleWide}
	args := make([]vxreflect.Value, ft.NumIn())
	func() {
		defer func() {
			if r := recover(); r != nil {
				err = vxfmt.Sprint("panic: ", r)
			}
		}()
		for i := range args {
			if !rec.valid[i] {
				args[i] = vxreflect.Zero(ft.In(i))
				continue
			}
			vxscaleBudget = 1 << 40
			vxscaleTotal = 3000000
			c := vxscaleCopy(rec.vals[i], map[vxscaleSeenKey]vxreflect.Value{})
			named := i < len(tg.Params) && fl.scaled(tg.Params[i])
			if tg.Solo {
				if named {
					fl.wide = true
					c = fl.scaleVal(c, 0)
					fl.wide = false
				}
			} else if named || c.Kind() == vxreflect.Ptr || c.Kind() == vxreflect.Struct || c.Kind() == vxreflect.Interface || (fl.wide && (c.Kind() == vxreflect.Slice || c.Kind() == vxreflect.Map)) {
				c = fl.scaleVal(c, 0)
			}
			args[i] = c
		}
	}()
	if err != "" {
		return 0, 0, err
	}
	return vxscaleInvoke(ft, vxreflect.ValueOf(tg.Fn), args)
}

func vxscaleVary(v vxreflect.Value, it int) vxreflect.Value {
	t := v.Type()
	switch t.Kind() {
	case vxreflect.String:
		out := vxreflect.New(t).Elem()
		out.SetString(v.String() + "#" + vxstrconv.Itoa(it))
		return out
	case vxreflect.Int, vxreflect.Int8, vxreflect.Int16, vxreflect.Int32, vxreflect.Int64:
		out := vxreflect.New(t).Elem()
		out.SetInt(v.Int() + int64(it))
		return out
	case vxreflect.Uint, vxreflect.Uint8, vxreflect.Uint16, vxreflect.Uint32, vxreflect.Uint64:
		out := vxreflect.New(t).Elem()
		out.SetUint(v.Uint() + uint64(it))
		return out
	case vxreflect.Struct:
		vxscaleBudget = 20000
		c := vxscaleCopy(v, map[vxscaleSeenKey]vxreflect.Value{})
		vxscalePerturb(c, it, false, 0)
		return c
	}
	return v
}

func vxscaleAccumCall(tg vxscaleTarget, n int) (d vxtime.Duration, out int, err string) {
	ft := vxreflect.TypeOf(tg.Fn)
	base := make([]vxreflect.Value, ft.NumIn())
	func() {
		defer func() {
			if r := recover(); r != nil {
				err = vxfmt.Sprint("panic: ", r)
			}
		}()
		rec := vxscaleSeeded[tg.Seed]
		usable := rec != nil && len(rec.vals) == ft.NumIn()
		fl := &vxscaleFiller{n: 4, set: map[string]bool{}, own: vxreflect.TypeOf(vxscaleTarget{}).PkgPath()}
		for i := range base {
			switch {
			case usable && rec.valid[i]:
				vxscaleBudget = 1 << 40
				base[i] = vxscaleCopy(rec.vals[i], map[vxscaleSeenKey]vxreflect.Value{})
			case usable:
				base[i] = vxreflect.Zero(ft.In(i))
			default:
				base[i] = fl.fill(ft.In(i), 4, 4, true, 0)
			}
		}
	}()
	if err != "" {
		return 0, 0, err
	}
	fn := vxreflect.ValueOf(tg.Fn)
	args := make([]vxreflect.Value, len(base))
	vxruntime.GC()
	start := vxtime.Now()
	func() {
		defer func() {
			if r := recover(); r != nil {
				err = vxfmt.Sprint("panic: ", r)
			}
		}()
		for it := 0; it < n; it++ {
			for k := range base {
				if tg.Recv && k == 0 {
					args[k] = base[k]
					continue
				}
				args[k] = vxscaleVary(base[k], it)
			}
			if ft.IsVariadic() {
				fn.CallSlice(args)
			} else {
				fn.Call(args)
			}
		}
	}()
	return vxtime.Since(start), 0, err
}

func vxscalePairCall(tg vxscaleTarget, n int) (d vxtime.Duration, out int, err string) {
	ft := vxreflect.TypeOf(tg.Fn)
	at := vxreflect.TypeOf(tg.Alt)
	base := make([]vxreflect.Value, ft.NumIn())
	alt := make([]vxreflect.Value, at.NumIn())
	func() {
		defer func() {
			if r := recover(); r != nil {
				err = vxfmt.Sprint("panic: ", r)
			}
		}()
		fl := &vxscaleFiller{n: 4, set: map[string]bool{}, own: vxreflect.TypeOf(vxscaleTarget{}).PkgPath()}
		load := func(dst []vxreflect.Value, ty vxreflect.Type, rec *vxscaleSeedRec) {
			usable := rec != nil && len(rec.vals) == ty.NumIn()
			for i := range dst {
				switch {
				case usable && rec.valid[i]:
					vxscaleBudget = 1 << 40
					dst[i] = vxscaleCopy(rec.vals[i], map[vxscaleSeenKey]vxreflect.Value{})
				case usable:
					dst[i] = vxreflect.Zero(ty.In(i))
				default:
					dst[i] = fl.fill(ty.In(i), 4, 4, true, 0)
				}
			}
		}
		load(base, ft, vxscaleSeeded[tg.Seed])
		if tg.AltSeed >= 0 {
			load(alt, at, vxscaleSeeded[tg.AltSeed])
		} else {
			load(alt, at, nil)
		}
		alt[0] = base[0]
	}()
	if err != "" {
		return 0, 0, err
	}
	run := func(fn vxreflect.Value, ty vxreflect.Type, src []vxreflect.Value, it int) {
		args := make([]vxreflect.Value, len(src))
		for k := range src {
			if k == 0 {
				args[k] = src[k]
				continue
			}
			args[k] = vxscaleVary(src[k], it)
		}
		if ty.IsVariadic() {
			fn.CallSlice(args)
		} else {
			fn.Call(args)
		}
	}
	vxruntime.GC()
	start := vxtime.Now()
	func() {
		defer func() {
			if r := recover(); r != nil {
				err = vxfmt.Sprint("panic: ", r)
			}
		}()
		fn, afn := vxreflect.ValueOf(tg.Fn), vxreflect.ValueOf(tg.Alt)
		for it := 0; it < n; it++ {
			run(fn, ft, base, it)
		}
		for it := 0; it < n; it++ {
			run(afn, at, alt, it)
		}
	}()
	return vxtime.Since(start), 0, err
}

func vxscalePartial(res vxscaleResult) vxscaleResult {
	var sizes []int
	var ns [][]int64
	var out []int
	for i := range res.Sizes {
		if len(res.Ns[i]) >= 3 {
			sizes = append(sizes, res.Sizes[i])
			ns = append(ns, res.Ns[i])
			out = append(out, res.Out[i])
		}
	}
	if len(sizes) < 3 {
		res.Err = "deadline"
		return res
	}
	res.Sizes, res.Ns, res.Out = sizes, ns, out
	return res
}

func vxscaleEmit(r vxscaleResult) {
	b, _ := vxjson.Marshal(r)
	vxos.Stdout.WriteString("VXSCALE " + string(b) + "\n")
}

type vxscaleCaller func(vxscaleTarget, int) (vxtime.Duration, int, string)

func vxscaleTime(id string, tg vxscaleTarget, call vxscaleCaller, seeded bool) {
	res := vxscaleResult{ID: id, Seeded: seeded, Wide: vxscaleWide, Stretch: vxscaleStretch, Pair: tg.AltName}
	deadline := vxtime.Now().Add(12 * vxtime.Second)
	n := 16
	for {
		d, _, err := call(tg, n)
		if err != "" {
			res.Err = err
			vxscaleEmit(res)
			return
		}
		if d >= 4*vxtime.Millisecond || n >= 1<<16 {
			break
		}
		if n >= 4096 && d < 60*vxtime.Microsecond {
			res.Err = "flat"
			vxscaleEmit(res)
			return
		}
		n *= 2
	}
	res.Sizes = []int{n, 2 * n, 4 * n, 8 * n}
	res.Ns = make([][]int64, 4)
	res.Out = make([]int, 4)
	call(tg, n)
	for r := 0; r < {{REPEATS}}; r++ {
		for i, sz := range res.Sizes {
			if vxtime.Now().After(deadline) {
				vxscaleEmit(vxscalePartial(res))
				return
			}
			d, out, err := call(tg, sz)
				if err != "" {
				res.Err = err
				vxscaleEmit(res)
				return
			}
			res.Ns[i] = append(res.Ns[i], d.Nanoseconds())
			res.Out[i] = out
		}
	}
	if seeded && !vxscaleWide && !tg.Solo {
		a, b := append([]int64(nil), res.Ns[0]...), append([]int64(nil), res.Ns[3]...)
		vxsort.Slice(a, func(x, y int) bool { return a[x] < a[y] })
		vxsort.Slice(b, func(x, y int) bool { return b[x] < b[y] })
		if float64(b[len(b)/2]) < 1.5*float64(a[len(a)/2]) {
			vxscaleWide = true
			vxscaleTime(id, tg, call, seeded)
			vxscaleWide = false
			return
		}
	}
	for _, mult := range []int{16, 32, 64} {
		k := len(res.Ns) - 1
		last := append([]int64(nil), res.Ns[k]...)
		vxsort.Slice(last, func(a, b int) bool { return last[a] < last[b] })
		if last[len(last)/2] > int64(150*vxtime.Millisecond) {
			break
		}
		sz := mult * n
		var ns []int64
		lastOut := 0
		for r := 0; r < {{REPEATS}}; r++ {
			d, out, err := call(tg, sz)
			if err != "" || vxtime.Now().After(deadline) {
				break
			}
			ns = append(ns, d.Nanoseconds())
			lastOut = out
		}
		if len(ns) != {{REPEATS}} {
			break
		}
		res.Sizes = append(res.Sizes, sz)
		res.Ns = append(res.Ns, ns)
		res.Out = append(res.Out, lastOut)
	}
	vxscaleEmit(res)
}

func vxscaleCount(id string, tg vxscaleTarget, call vxscaleCaller, seeded bool) {
	res := vxscaleResult{ID: id, Seeded: seeded, Sizes: []int{128, 256, 512, 1024}}
	vxscaleOn = true
	defer func() { vxscaleOn = false }()
	for _, sz := range res.Sizes {
		vxscaleSites = map[int]map[string]int{}
		_, _, err := call(tg, sz)
		if err != "" {
			res.Err = err
			vxscaleEmit(res)
			return
		}
		var stats []vxscaleHitStat
		for site, m := range vxscaleSites {
			st := vxscaleHitStat{Site: site, Keys: len(m)}
			for _, c := range m {
				st.Total += c
				if c > st.Max {
					st.Max = c
				}
			}
			stats = append(stats, st)
		}
		res.Hits = append(res.Hits, stats)
	}
	vxscaleEmit(res)
}

func vxscaleSoloFields(tg vxscaleTarget) []string {
	ft := vxreflect.TypeOf(tg.Fn)
	var out []string
	for i := 0; i < ft.NumIn() && i < len(tg.Params); i++ {
		if len(tg.Scale) == 0 || tg.Scale[0] != tg.Params[i] {
			continue
		}
		t := ft.In(i)
		for t.Kind() == vxreflect.Ptr {
			t = t.Elem()
		}
		if t.Kind() != vxreflect.Struct {
			return nil
		}
		for k := 0; k < t.NumField(); k++ {
			switch t.Field(k).Type.Kind() {
			case vxreflect.Slice, vxreflect.Map, vxreflect.String:
				out = append(out, t.Field(k).Name)
			}
		}
	}
	return out
}

func VxscaleRun() {
	vxscaleSeeding = false
	if vxflag.NArg() < 1 || vxflag.Arg(0) != "batch" {
		return
	}
	only := map[string]bool{}
	if vxflag.NArg() > 1 {
		for _, id := range vxstrings.Split(vxflag.Arg(1), ",") {
			only[id] = true
		}
	}
	ids := make([]string, 0, len(vxscaleTargets))
	for id := range vxscaleTargets {
		if len(only) == 0 || only[id] {
			ids = append(ids, id)
		}
	}
	vxsort.Slice(ids, func(a, b int) bool {
		x, _ := vxstrconv.Atoi(ids[a][1:])
		y, _ := vxstrconv.Atoi(ids[b][1:])
		return x < y
	})
	for _, id := range ids {
		tg := vxscaleTargets[id]
		if tg.Count != vxscaleCounting {
			continue
		}
		seeded := vxscaleSeeded[tg.Seed] != nil
		if tg.Count {
			vxscaleCount(id, tg, vxscaleSeededCall, seeded)
			continue
		}
		recs := []*vxscaleSeedRec{vxscaleSeeded[tg.Seed]}
		for _, alt := range vxscaleSeedAlts[tg.Seed] {
			if alt != recs[0] && (len(recs) < 3) {
				recs = append(recs, alt)
			}
		}
		largest := vxscaleSeeded[tg.Seed]
		for _, rec := range recs {
			vxscaleSeeded[tg.Seed] = rec
			if tg.Accum && tg.Alt != nil {
				vxscaleTime(id, tg, vxscalePairCall, false)
			} else if tg.Accum {
				vxscaleTime(id, tg, vxscaleAccumCall, false)
			} else {
				for _, stretch := range []bool{false, true} {
					vxscaleStretch = stretch
					if fields := vxscaleSoloFields(tg); tg.Solo && len(fields) > 0 {
						for _, name := range fields {
							vxscaleOnly = name
							vxscaleTime(id, tg, vxscaleSeededCall, seeded)
						}
						vxscaleOnly = ""
					} else {
						vxscaleTime(id, tg, vxscaleSeededCall, seeded)
					}
				}
				vxscaleStretch = false
			}
		}
		vxscaleSeeded[tg.Seed] = largest
	}
}

func TestVxScaleProbe(t *vxtesting.T) {
	vxscaleSeeding = false
	if vxscaleInline {
		VxscaleRun()
		return
	}
	if vxflag.NArg() < 2 {
		return
	}
	tg, ok := vxscaleTargets[vxflag.Arg(0)]
	if !ok {
		return
	}
	if vxflag.Arg(1) == "count" {
		vxscaleCount(vxflag.Arg(0), tg, vxscaleCall, false)
		return
	}
	vxscaleTime(vxflag.Arg(0), tg, vxscaleCall, false)
}
`
