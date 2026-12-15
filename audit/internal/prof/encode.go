package prof

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"math/bits"
	"slices"
	"strings"
)

type strtab struct {
	idx  map[string]int64
	list []string
}

func newStrtab() *strtab {
	return &strtab{idx: map[string]int64{"": 0}, list: []string{""}}
}

func (s *strtab) id(v string) int64 {
	if i, ok := s.idx[v]; ok {
		return i
	}
	i := int64(len(s.list))
	s.idx[v] = i
	s.list = append(s.list, v)
	return i
}

func (e *encoder) valueType(num int, t ValueType, st *strtab) {
	start := e.open(num)
	e.int(1, st.id(t.Type))
	e.int(2, st.id(t.Unit))
	e.close(start)
}

func (p *Profile) encodedSize() int {
	n := 64 * (len(p.Locations) + 3*len(p.Functions))
	for i := range p.Samples {
		s := &p.Samples[i]
		n += 16 + 2*len(s.LocationIDs) + 5*len(s.Values) + 8*len(s.Labels)
	}
	return n
}

func (p *Profile) marshal() []byte {
	st := newStrtab()
	e := encoder{make([]byte, 0, p.encodedSize())}
	for _, t := range p.SampleTypes {
		e.valueType(1, t, st)
	}
	var tags labelCache
	for i := range p.Samples {
		s := &p.Samples[i]
		start := e.open(2)
		packed(&e, 1, s.LocationIDs)
		packed(&e, 2, s.Values)
		e.b = append(e.b, tags.encode(s.Labels, st)...)
		e.close(start)
	}
	for _, l := range p.Locations {
		start := e.open(4)
		e.uint(1, l.ID)
		e.uint(3, l.Address)
		for _, ln := range l.Lines {
			at := e.open(4)
			e.uint(1, ln.FuncID)
			e.int(2, ln.Line)
			e.close(at)
		}
		e.close(start)
	}
	for _, f := range p.Functions {
		start := e.open(5)
		name := st.id(f.Name)
		e.uint(1, f.ID)
		e.int(2, name)
		e.int(3, name)
		e.int(4, st.id(f.File))
		e.int(5, f.StartLine)
		e.close(start)
	}
	e.int(9, p.TimeNanos)
	e.int(10, p.DurationNanos)
	if p.PeriodType != (ValueType{}) {
		e.valueType(11, p.PeriodType, st)
	}
	e.int(12, p.Period)
	if p.DefaultSampleType != "" {
		e.int(14, st.id(p.DefaultSampleType))
	}
	for _, s := range st.list {
		e.string(6, s)
	}
	return e.b
}

type labelCache struct {
	labels []Label
	enc    encoder
}

func (c *labelCache) encode(labels []Label, st *strtab) []byte {
	if len(labels) == 0 {
		return nil
	}
	if len(labels) == len(c.labels) && &labels[0] == &c.labels[0] {
		return c.enc.b
	}
	c.labels, c.enc.b = labels, c.enc.b[:0]
	for _, l := range labels {
		start := c.enc.open(3)
		c.enc.int(1, st.id(l.Key))
		c.enc.int(2, st.id(l.Str))
		c.enc.close(start)
	}
	return c.enc.b
}

// Encode writes p as a gzip-compressed profile.proto that go tool pprof reads.
func (p *Profile) Encode(w io.Writer) error {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write(p.marshal()); err != nil {
		return fmt.Errorf("encode profile: %w", err)
	}
	if err := zw.Close(); err != nil {
		return fmt.Errorf("encode profile: %w", err)
	}
	_, err := w.Write(buf.Bytes())
	return err
}

type funcKey struct {
	name, file string
}

// Builder merges profiles into one with its own sample types, deduplicating functions and locations.
type Builder struct {
	p      *Profile
	funcs  map[funcKey]uint64
	stacks map[uint64]uint64
	addrs  map[uint64]uint64
	next   []uint64
	lines  []Line
	memos  map[tableKey]*memo
}

type tableKey struct {
	locs    **Location
	funcs   **Function
	nl, nfn int
}

type memo struct {
	x    index
	dest []uint64
}

// NewBuilder starts an empty merged profile with the given value columns.
func NewBuilder(types []ValueType) *Builder {
	return &Builder{
		p:      &Profile{SampleTypes: types, PeriodType: ValueType{"cpu", "nanoseconds"}, Period: 10_000_000, DefaultSampleType: types[0].Type},
		funcs:  map[funcKey]uint64{},
		stacks: map[uint64]uint64{},
		addrs:  map[uint64]uint64{},
		memos:  map[tableKey]*memo{},
	}
}

func (b *Builder) memo(src *Profile) *memo {
	k := tableKey{locs: first(src.Locations), funcs: first(src.Functions), nl: len(src.Locations), nfn: len(src.Functions)}
	m := b.memos[k]
	if m == nil {
		m = &memo{x: src.index(), dest: make([]uint64, len(src.Locations))}
		b.memos[k] = m
	}
	return m
}

// Add copies the samples of src, mapping its column i to column dest[i] (-1 drops it) and tagging each sample with labels.
func (b *Builder) Add(src *Profile, dest []int, labels []Label) {
	m := b.memo(src)
	frames := 0
	for i := range src.Samples {
		frames += len(src.Samples[i].LocationIDs)
	}
	width := len(b.p.SampleTypes)
	ids := make([]uint64, 0, frames)
	values := make([]int64, len(src.Samples)*width)
	b.p.Samples = slices.Grow(b.p.Samples, len(src.Samples))
	for n := range src.Samples {
		s := &src.Samples[n]
		out := Sample{Values: values[:width:width], Labels: labels}
		values = values[width:]
		for i, v := range s.Values {
			if i < len(dest) && dest[i] >= 0 {
				out.Values[dest[i]] += v
			}
		}
		start := len(ids)
		for _, lid := range s.LocationIDs {
			at := m.x.loc(lid)
			if at < 0 {
				continue
			}
			if m.dest[at] == 0 {
				m.dest[at] = b.location(src.Locations[at], &m.x)
			}
			ids = append(ids, m.dest[at])
		}
		if len(ids) > start {
			out.LocationIDs = ids[start:len(ids):len(ids)]
		}
		b.p.Samples = append(b.p.Samples, out)
	}
	if src.DurationNanos > b.p.DurationNanos {
		b.p.DurationNanos = src.DurationNanos
	}
}

func (b *Builder) location(l *Location, x *index) uint64 {
	if len(l.Lines) == 0 {
		id, ok := b.addrs[l.Address]
		if !ok {
			id = b.addLocation(l.Address, []Line{})
			b.addrs[l.Address] = id
		}
		return id
	}
	b.lines = b.lines[:0]
	hash := uint64(len(l.Lines))
	for _, ln := range l.Lines {
		f := &Function{}
		if at := x.fn(ln.FuncID); at < len(x.funcs) {
			f = x.funcs[at]
		}
		id := b.function(f)
		b.lines = append(b.lines, Line{FuncID: id, Line: ln.Line})
		hash = mix(mix(hash, id), uint64(ln.Line))
	}
	first := b.stacks[hash]
	for id := first; id != 0; id = b.next[id-1] {
		if slices.Equal(b.p.Locations[id-1].Lines, b.lines) {
			return id
		}
	}
	id := b.addLocation(l.Address, slices.Clone(b.lines))
	b.next[id-1] = first
	b.stacks[hash] = id
	return id
}

func (b *Builder) addLocation(addr uint64, lines []Line) uint64 {
	id := uint64(len(b.p.Locations) + 1)
	b.p.Locations = append(b.p.Locations, &Location{ID: id, Address: addr, Lines: lines})
	b.next = append(b.next, 0)
	return id
}

func first[T any](s []T) *T {
	if len(s) == 0 {
		return nil
	}
	return &s[0]
}

func mix(h, v uint64) uint64 {
	hi, lo := bits.Mul64(h^0x9e3779b97f4a7c15, v^0xbf58476d1ce4e5b9)
	return hi ^ lo
}

func (b *Builder) function(f *Function) uint64 {
	k := funcKey{f.Name, f.File}
	if id, ok := b.funcs[k]; ok {
		return id
	}
	id := uint64(len(b.p.Functions) + 1)
	b.p.Functions = append(b.p.Functions, &Function{ID: id, Name: f.Name, File: f.File, StartLine: f.StartLine})
	b.funcs[k] = id
	return id
}

// Profile returns the merged profile.
func (b *Builder) Profile() *Profile {
	fillStartLines(b.p)
	return b.p
}

func fillStartLines(p *Profile) {
	if !slices.ContainsFunc(p.Functions, func(f *Function) bool { return f.StartLine <= 0 }) {
		return
	}
	first := map[uint64]int64{}
	for _, loc := range p.Locations {
		for _, ln := range loc.Lines {
			if ln.Line > 0 && (first[ln.FuncID] == 0 || ln.Line < first[ln.FuncID]) {
				first[ln.FuncID] = ln.Line
			}
		}
	}
	decls := map[string]map[string]int64{}
	for _, f := range p.Functions {
		if f.StartLine > 0 {
			continue
		}
		if line := declStartLine(decls, f); line > 0 {
			f.StartLine = line
		} else if first[f.ID] > 0 {
			f.StartLine = first[f.ID]
		} else {
			f.StartLine = 1
		}
	}
}

func declStartLine(cache map[string]map[string]int64, f *Function) int64 {
	if f.File == "" {
		return 0
	}
	m, ok := cache[f.File]
	if !ok {
		m = parseDeclLines(f.File)
		cache[f.File] = m
	}
	return m[declKey(f.Name)]
}

func parseDeclLines(path string) map[string]int64 {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
	if err != nil {
		return nil
	}
	out := map[string]int64{}
	for _, d := range file.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok {
			continue
		}
		key := fd.Name.Name
		if fd.Recv != nil && len(fd.Recv.List) == 1 {
			key = recvName(fd.Recv.List[0].Type) + "." + key
		}
		out[key] = int64(fset.Position(fd.Pos()).Line)
	}
	return out
}

func recvName(e ast.Expr) string {
	switch t := e.(type) {
	case *ast.StarExpr:
		return recvName(t.X)
	case *ast.IndexExpr:
		return recvName(t.X)
	case *ast.IndexListExpr:
		return recvName(t.X)
	case *ast.Ident:
		return t.Name
	}
	return ""
}

func declKey(name string) string {
	name = genericArgs.ReplaceAllString(name, "")
	name = name[strings.LastIndex(name, "/")+1:]
	if i := strings.Index(name, "."); i >= 0 {
		name = name[i+1:]
	}
	name = strings.NewReplacer("(*", "", ")", "").Replace(name)
	return name
}
