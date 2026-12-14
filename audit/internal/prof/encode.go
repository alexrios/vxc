package prof

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"strconv"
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

func (s *strtab) valueType(t ValueType) []byte {
	var e encoder
	e.int(1, s.id(t.Type))
	e.int(2, s.id(t.Unit))
	return e.b
}

func (p *Profile) marshal() []byte {
	st := newStrtab()
	var e encoder
	for _, t := range p.SampleTypes {
		e.bytes(1, st.valueType(t))
	}
	for _, s := range p.Samples {
		e.bytes(2, sampleBytes(s, st))
	}
	for _, l := range p.Locations {
		e.bytes(4, locationBytes(l))
	}
	for _, f := range p.Functions {
		var fe encoder
		fe.uint(1, f.ID)
		fe.int(2, st.id(f.Name))
		fe.int(3, st.id(f.Name))
		fe.int(4, st.id(f.File))
		fe.int(5, f.StartLine)
		e.bytes(5, fe.b)
	}
	e.int(9, p.TimeNanos)
	e.int(10, p.DurationNanos)
	if p.PeriodType != (ValueType{}) {
		e.bytes(11, st.valueType(p.PeriodType))
	}
	e.int(12, p.Period)
	if p.DefaultSampleType != "" {
		e.int(14, st.id(p.DefaultSampleType))
	}
	var out encoder
	out.b = e.b
	for _, s := range st.list {
		out.bytes(6, []byte(s))
	}
	return out.b
}

func sampleBytes(s Sample, st *strtab) []byte {
	var e encoder
	e.packed(1, s.LocationIDs)
	vs := make([]uint64, len(s.Values))
	for i, v := range s.Values {
		vs[i] = uint64(v)
	}
	e.packed(2, vs)
	for _, l := range s.Labels {
		var le encoder
		le.int(1, st.id(l.Key))
		le.int(2, st.id(l.Str))
		e.bytes(3, le.b)
	}
	return e.b
}

func locationBytes(l *Location) []byte {
	var e encoder
	e.uint(1, l.ID)
	e.uint(3, l.Address)
	for _, ln := range l.Lines {
		var le encoder
		le.uint(1, ln.FuncID)
		le.int(2, ln.Line)
		e.bytes(4, le.b)
	}
	return e.b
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
	p     *Profile
	funcs map[funcKey]uint64
	locs  map[string]uint64
}

// NewBuilder starts an empty merged profile with the given value columns.
func NewBuilder(types []ValueType) *Builder {
	return &Builder{
		p:     &Profile{SampleTypes: types, PeriodType: ValueType{"cpu", "nanoseconds"}, Period: 10_000_000, DefaultSampleType: types[0].Type},
		funcs: map[funcKey]uint64{},
		locs:  map[string]uint64{},
	}
}

// Add copies the samples of src, mapping its column i to column dest[i] (-1 drops it) and tagging each sample with labels.
func (b *Builder) Add(src *Profile, dest []int, labels []Label) {
	t := src.tables()
	for _, s := range src.Samples {
		out := Sample{Values: make([]int64, len(b.p.SampleTypes)), Labels: labels}
		for i, v := range s.Values {
			if i < len(dest) && dest[i] >= 0 {
				out.Values[dest[i]] += v
			}
		}
		for _, lid := range s.LocationIDs {
			if loc := t.locs[lid]; loc != nil {
				out.LocationIDs = append(out.LocationIDs, b.location(loc, t))
			}
		}
		b.p.Samples = append(b.p.Samples, out)
	}
	if src.DurationNanos > b.p.DurationNanos {
		b.p.DurationNanos = src.DurationNanos
	}
}

func (b *Builder) location(l *Location, t tables) uint64 {
	lines := make([]Line, len(l.Lines))
	key := make([]byte, 0, 24*len(l.Lines))
	for i, ln := range l.Lines {
		f := t.funcs[ln.FuncID]
		if f == nil {
			f = &Function{}
		}
		lines[i] = Line{FuncID: b.function(f), Line: ln.Line}
		key = strconv.AppendUint(key, lines[i].FuncID, 10)
		key = append(key, ':')
		key = strconv.AppendInt(key, ln.Line, 10)
		key = append(key, ';')
	}
	k := string(key)
	if len(lines) == 0 {
		k = "addr:" + strconv.FormatUint(l.Address, 10)
	}
	if id, ok := b.locs[k]; ok {
		return id
	}
	id := uint64(len(b.p.Locations) + 1)
	b.p.Locations = append(b.p.Locations, &Location{ID: id, Address: l.Address, Lines: lines})
	b.locs[k] = id
	return id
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
