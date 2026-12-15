package prof

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"encoding/binary"
	"fmt"
	"slices"
	"strings"
	"sync"
)

// ValueType names one value column of a profile, such as cpu in nanoseconds.
type ValueType struct{ Type, Unit string }

// Function is one function of the symbol table.
type Function struct {
	ID        uint64
	Name      string
	File      string
	StartLine int64
}

// Line is a source line inside a function; inlined frames give several per location.
type Line struct {
	FuncID uint64
	Line   int64
}

// Location is one program counter; Lines[0] is the innermost frame.
type Location struct {
	ID      uint64
	Address uint64
	Lines   []Line
}

// Label is a string tag on a sample.
type Label struct{ Key, Str string }

// Sample is one stack, leaf first, with one value per sample type.
type Sample struct {
	LocationIDs []uint64
	Values      []int64
	Labels      []Label
}

// Profile is a decoded profile.proto message.
type Profile struct {
	SampleTypes       []ValueType
	Samples           []Sample
	Locations         []*Location
	Functions         []*Function
	PeriodType        ValueType
	Period            int64
	TimeNanos         int64
	DurationNanos     int64
	DefaultSampleType string
}

type rawType struct{ typ, unit int64 }

func decodeType(b []byte) (t rawType, err error) {
	for f := (fields{b: b}); len(f.b) > 0; {
		if err := f.next(); err != nil {
			return t, err
		}
		switch f.num {
		case 1:
			t.typ = int64(f.v)
		case 2:
			t.unit = int64(f.v)
		}
	}
	return t, nil
}

type inflater struct {
	src bytes.Reader
	zr  gzip.Reader
	out bytes.Buffer
}

var inflaters = sync.Pool{New: func() any { return new(inflater) }}

const (
	inflateRatio  = 16
	inflateRetain = 4 << 20
)

func (z *inflater) inflate(data []byte) ([]byte, error) {
	z.src.Reset(data)
	z.out.Reset()
	if err := z.zr.Reset(&z.src); err != nil {
		return nil, err
	}
	size := uint64(binary.LittleEndian.Uint32(data[len(data)-4:]))
	z.out.Grow(int(min(size, inflateRatio*uint64(len(data)))) + bytes.MinRead)
	_, err := z.out.ReadFrom(&z.zr)
	return z.out.Bytes(), err
}

func (z *inflater) release() {
	z.src.Reset(nil)
	if z.out.Cap() > inflateRetain {
		z.out = bytes.Buffer{}
	}
	inflaters.Put(z)
}

// Decode parses a gzip-compressed or raw profile.proto.
func Decode(data []byte) (*Profile, error) {
	if len(data) >= 2 && data[0] == 0x1f && data[1] == 0x8b {
		z := inflaters.Get().(*inflater)
		defer z.release()
		var err error
		if data, err = z.inflate(data); err != nil {
			return nil, fmt.Errorf("profile gzip: %w", err)
		}
	}
	var d decoder
	d.reserve(data)
	if err := d.decode(data); err != nil {
		return nil, err
	}
	return d.finish(), nil
}

type decoder struct {
	p        Profile
	text     strings.Builder
	strs     []string
	types    []rawType
	period   rawType
	defaultT int64
	funcs    []rawFunc
	locs     []Location
	lines    arena[Line]
	ids      arena[uint64]
	values   arena[int64]
	labelled []labelled
	labels   []rawLabel
}

type labelled struct{ sample, labels int }

type rawFunc struct {
	id, name, file, start int64
}

type rawLabel struct{ key, str int64 }

func (d *decoder) reserve(data []byte) {
	var count, size [7]int
	for f := (fields{b: data}); len(f.b) > 0 && f.next() == nil; {
		if f.num > 0 && f.num < len(count) {
			count[f.num]++
			size[f.num] += len(f.data)
		}
	}
	if count[2] > 0 {
		d.p.Samples = make([]Sample, 0, count[2])
	}
	if count[4] > 0 {
		d.p.Locations = make([]*Location, 0, count[4])
		d.locs = make([]Location, 0, count[4])
	}
	d.funcs = make([]rawFunc, 0, count[5])
	d.strs = make([]string, 0, count[6])
	d.text.Grow(size[6])
	d.ids.left, d.values.left, d.lines.left = size[2], size[2], size[4]/2
}

func (d *decoder) decode(data []byte) error {
	for f := (fields{b: data}); len(f.b) > 0; {
		if err := f.next(); err != nil {
			return err
		}
		var err error
		switch f.num {
		case 1:
			var t rawType
			t, err = decodeType(f.data)
			d.types = append(d.types, t)
		case 2:
			err = d.sample(f.data)
		case 4:
			err = d.location(f.data)
		case 5:
			err = d.function(f.data)
		case 6:
			at := d.text.Len()
			d.text.Write(f.data)
			d.strs = append(d.strs, d.text.String()[at:])
		case 9:
			d.p.TimeNanos = int64(f.v)
		case 10:
			d.p.DurationNanos = int64(f.v)
		case 11:
			d.period, err = decodeType(f.data)
		case 12:
			d.p.Period = int64(f.v)
		case 14:
			d.defaultT = int64(f.v)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (d *decoder) sample(b []byte) error {
	d.p.Samples = append(d.p.Samples, Sample{})
	s := &d.p.Samples[len(d.p.Samples)-1]
	before := len(d.labels)
	for f := (fields{b: b}); len(f.b) > 0; {
		if err := f.next(); err != nil {
			return err
		}
		var err error
		switch f.num {
		case 1:
			s.LocationIDs, err = appendVarints(s.LocationIDs, &f, &d.ids)
		case 2:
			s.Values, err = appendVarints(s.Values, &f, &d.values)
		case 3:
			var l rawLabel
			l, err = decodeLabel(f.data)
			d.labels = append(d.labels, l)
		}
		if err != nil {
			return err
		}
	}
	if n := len(d.labels) - before; n > 0 {
		d.labelled = append(d.labelled, labelled{len(d.p.Samples) - 1, n})
	}
	d.ids.left -= len(b)
	d.values.left -= len(b)
	return nil
}

func appendVarints[T int64 | uint64](dst []T, f *fields, a *arena[T]) ([]T, error) {
	if f.wire == wireVarint {
		if dst == nil {
			dst = a.take(1)[:0]
		}
		return append(dst, T(f.v)), nil
	}
	n := countVarints(f.data)
	if n == 0 {
		if len(f.data) > 0 {
			return dst, errTruncated
		}
		return dst, nil
	}
	if dst == nil {
		dst = a.take(n)
		return dst, unpack(dst, f.data)
	}
	at := len(dst)
	dst = slices.Grow(dst, n)[:at+n]
	return dst, unpack(dst[at:], f.data)
}

func decodeLabel(b []byte) (l rawLabel, err error) {
	for f := (fields{b: b}); len(f.b) > 0; {
		if err := f.next(); err != nil {
			return l, err
		}
		switch f.num {
		case 1:
			l.key = int64(f.v)
		case 2:
			l.str = int64(f.v)
		}
	}
	return l, nil
}

func (d *decoder) location(b []byte) error {
	d.locs = append(d.locs, Location{})
	l := &d.locs[len(d.locs)-1]
	for f := (fields{b: b}); len(f.b) > 0; {
		if err := f.next(); err != nil {
			return err
		}
		switch f.num {
		case 1:
			l.ID = f.v
		case 3:
			l.Address = f.v
		case 4:
			ln, err := decodeLine(f.data)
			if err != nil {
				return err
			}
			if l.Lines == nil {
				l.Lines = d.lines.take(1)[:0]
			}
			l.Lines = append(l.Lines, ln)
		}
	}
	d.p.Locations = append(d.p.Locations, l)
	return nil
}

func decodeLine(b []byte) (ln Line, err error) {
	for f := (fields{b: b}); len(f.b) > 0; {
		if err := f.next(); err != nil {
			return ln, err
		}
		switch f.num {
		case 1:
			ln.FuncID = f.v
		case 2:
			ln.Line = int64(f.v)
		}
	}
	return ln, nil
}

func (d *decoder) function(b []byte) error {
	var r rawFunc
	for f := (fields{b: b}); len(f.b) > 0; {
		if err := f.next(); err != nil {
			return err
		}
		switch f.num {
		case 1:
			r.id = int64(f.v)
		case 2:
			r.name = int64(f.v)
		case 4:
			r.file = int64(f.v)
		case 5:
			r.start = int64(f.v)
		}
	}
	d.funcs = append(d.funcs, r)
	return nil
}

func (d *decoder) str(i int64) string {
	if i < 0 || int(i) >= len(d.strs) {
		return ""
	}
	return d.strs[i]
}

func (d *decoder) finish() *Profile {
	for _, t := range d.types {
		d.p.SampleTypes = append(d.p.SampleTypes, ValueType{d.str(t.typ), d.str(t.unit)})
	}
	d.p.PeriodType = ValueType{d.str(d.period.typ), d.str(d.period.unit)}
	d.p.DefaultSampleType = d.str(d.defaultT)
	if len(d.funcs) > 0 {
		funcs := make([]Function, len(d.funcs))
		d.p.Functions = make([]*Function, len(d.funcs))
		for i, r := range d.funcs {
			funcs[i] = Function{ID: uint64(r.id), Name: d.str(r.name), File: d.str(r.file), StartLine: r.start}
			d.p.Functions[i] = &funcs[i]
		}
	}
	labels := make([]Label, len(d.labels))
	for i, l := range d.labels {
		labels[i] = Label{d.str(l.key), d.str(l.str)}
	}
	for _, l := range d.labelled {
		d.p.Samples[l.sample].Labels = labels[:l.labels:l.labels]
		labels = labels[l.labels:]
	}
	p := d.p
	return &p
}

// TypeIndex returns the column of the sample type named name, or -1.
func (p *Profile) TypeIndex(name string) int {
	return slices.IndexFunc(p.SampleTypes, func(t ValueType) bool { return t.Type == name })
}

// FuncStat is the cost of one function in one column: Flat is its own, Cum includes its callees.
type FuncStat struct {
	Name string `json:"name"`
	File string `json:"file"`
	Flat int64  `json:"flat"`
	Cum  int64  `json:"cum"`
}

type tables struct {
	locs  map[uint64]*Location
	funcs map[uint64]*Function
}

func (p *Profile) tables() tables {
	t := tables{locs: make(map[uint64]*Location, len(p.Locations)), funcs: make(map[uint64]*Function, len(p.Functions))}
	for _, l := range p.Locations {
		t.locs[l.ID] = l
	}
	for _, f := range p.Functions {
		t.funcs[f.ID] = f
	}
	return t
}

type index struct {
	locs      []*Location
	funcs     []*Function
	locAt     map[uint64]int32
	funcAt    map[uint64]int32
	strangers map[uint64]int32
}

func (p *Profile) index() index {
	x := index{locs: p.Locations, funcs: p.Functions}
	for i, l := range p.Locations {
		if l.ID != uint64(i+1) {
			x.locAt = make(map[uint64]int32, len(p.Locations))
			break
		}
	}
	for i, f := range p.Functions {
		if f.ID != uint64(i+1) {
			x.funcAt = make(map[uint64]int32, len(p.Functions))
			break
		}
	}
	if x.locAt != nil {
		for i, l := range p.Locations {
			x.locAt[l.ID] = int32(i)
		}
	}
	if x.funcAt != nil {
		for i, f := range p.Functions {
			x.funcAt[f.ID] = int32(i)
		}
	}
	return x
}

func (x *index) loc(id uint64) int {
	if x.locAt == nil {
		if id-1 < uint64(len(x.locs)) {
			return int(id - 1)
		}
		return -1
	}
	if i, ok := x.locAt[id]; ok {
		return int(i)
	}
	return -1
}

func (x *index) fn(id uint64) int {
	if x.funcAt == nil {
		if id-1 < uint64(len(x.funcs)) {
			return int(id - 1)
		}
	} else if i, ok := x.funcAt[id]; ok {
		return int(i)
	}
	i, ok := x.strangers[id]
	if !ok {
		if x.strangers == nil {
			x.strangers = map[uint64]int32{}
		}
		i = int32(len(x.funcs) + len(x.strangers))
		x.strangers[id] = i
	}
	return int(i)
}

type cost struct {
	flat, cum int64
	sample    int32
	state     uint8
}

const (
	costKnown = 1 << iota
	costOwner
	costShown
)

// Top sums column col per function, sorted by flat then cum; a frame counts once per stack in Cum.
func (p *Profile) Top(col int) []FuncStat {
	if col < 0 || col >= len(p.SampleTypes) {
		return nil
	}
	x := p.index()
	costs := make([]cost, len(p.Functions))
	shown := 0
	for n := range p.Samples {
		s := &p.Samples[n]
		if col >= len(s.Values) || s.Values[col] == 0 {
			continue
		}
		v, stack := s.Values[col], int32(n+1)
		for i, lid := range s.LocationIDs {
			at := x.loc(lid)
			if at < 0 {
				continue
			}
			for j, ln := range p.Locations[at].Lines {
				fn := x.fn(ln.FuncID)
				if fn >= len(costs) {
					costs = append(costs, cost{})
				}
				c := &costs[fn]
				if c.state&costKnown == 0 {
					c.state |= costKnown
					if fn < len(p.Functions) && strings.Contains(p.Functions[fn].Name, "."+ownerPrefix) {
						c.state |= costOwner
					}
				}
				counted := false
				if i == 0 && j == 0 {
					c.flat += v
					counted = true
				}
				if c.sample != stack {
					c.sample = stack
					if c.state&costOwner == 0 {
						c.cum += v
						counted = true
					}
				}
				if counted && c.state&costShown == 0 {
					c.state |= costShown
					shown++
				}
			}
		}
	}
	return x.stats(costs, shown)
}

func (x *index) stats(costs []cost, shown int) []FuncStat {
	out := make([]FuncStat, 0, shown)
	for i, f := range x.funcs {
		if c := &costs[i]; c.state&costShown != 0 {
			out = append(out, FuncStat{Name: f.Name, File: f.File, Flat: c.flat, Cum: c.cum})
		}
	}
	for id, i := range x.strangers {
		if c := &costs[i]; c.state&costShown != 0 {
			out = append(out, FuncStat{Name: fmt.Sprintf("func#%d", id), Flat: c.flat, Cum: c.cum})
		}
	}
	slices.SortFunc(out, func(a, b FuncStat) int {
		if a.Flat != b.Flat {
			return cmp.Compare(b.Flat, a.Flat)
		}
		if a.Cum != b.Cum {
			return cmp.Compare(b.Cum, a.Cum)
		}
		return strings.Compare(a.Name, b.Name)
	})
	return out
}

// Total sums column col over every sample.
func (p *Profile) Total(col int) int64 {
	var n int64
	for _, s := range p.Samples {
		if col >= 0 && col < len(s.Values) {
			n += s.Values[col]
		}
	}
	return n
}
