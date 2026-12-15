package prof

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"encoding/binary"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
)

type baseField struct {
	num  int
	wire int
	v    uint64
	data []byte
}

func baseEachField(b []byte, fn func(f baseField) error) error {
	for len(b) > 0 {
		tag, n := binary.Uvarint(b)
		if n <= 0 {
			return errTruncated
		}
		b = b[n:]
		f := baseField{num: int(tag >> 3), wire: int(tag & 7)}
		switch f.wire {
		case wireVarint:
			v, n := binary.Uvarint(b)
			if n <= 0 {
				return errTruncated
			}
			f.v, b = v, b[n:]
		case wireBytes:
			l, n := binary.Uvarint(b)
			if n <= 0 || uint64(len(b)-n) < l {
				return errTruncated
			}
			f.data, b = b[n:n+int(l)], b[n+int(l):]
		case wireFixed64:
			if len(b) < 8 {
				return errTruncated
			}
			f.v, b = binary.LittleEndian.Uint64(b), b[8:]
		case wireFixed32:
			if len(b) < 4 {
				return errTruncated
			}
			f.v, b = uint64(binary.LittleEndian.Uint32(b)), b[4:]
		default:
			return fmt.Errorf("profile: unsupported wire type %d", f.wire)
		}
		if err := fn(f); err != nil {
			return err
		}
	}
	return nil
}

func (f baseField) varints() ([]uint64, error) {
	if f.wire == wireVarint {
		return []uint64{f.v}, nil
	}
	var out []uint64
	b := f.data
	for len(b) > 0 {
		v, n := binary.Uvarint(b)
		if n <= 0 {
			return nil, errTruncated
		}
		out = append(out, v)
		b = b[n:]
	}
	return out, nil
}

type baseRawType struct{ typ, unit int64 }

func baseDecodeType(b []byte) (baseRawType, error) {
	var t baseRawType
	err := baseEachField(b, func(f baseField) error {
		switch f.num {
		case 1:
			t.typ = int64(f.v)
		case 2:
			t.unit = int64(f.v)
		}
		return nil
	})
	return t, err
}

// Decode parses a gzip-compressed or raw profile.proto.
func baseDecode(data []byte) (*Profile, error) {
	if len(data) >= 2 && data[0] == 0x1f && data[1] == 0x8b {
		zr, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("profile gzip: %w", err)
		}
		if data, err = io.ReadAll(zr); err != nil {
			return nil, fmt.Errorf("profile gzip: %w", err)
		}
	}
	d := &baseDecoder{}
	if err := baseEachField(data, d.field); err != nil {
		return nil, err
	}
	return d.finish()
}

type baseDecoder struct {
	p        Profile
	strs     []string
	types    []baseRawType
	period   baseRawType
	defaultT int64
	funcs    []baseRawFunc
	labelIdx []int
	labels   [][]baseRawLabel
}

type baseRawFunc struct {
	id, name, file, start int64
}

func (d *baseDecoder) field(f baseField) error {
	switch f.num {
	case 1:
		t, err := baseDecodeType(f.data)
		d.types = append(d.types, t)
		return err
	case 2:
		return d.sample(f.data)
	case 4:
		return d.location(f.data)
	case 5:
		return d.function(f.data)
	case 6:
		d.strs = append(d.strs, string(f.data))
	case 9:
		d.p.TimeNanos = int64(f.v)
	case 10:
		d.p.DurationNanos = int64(f.v)
	case 11:
		t, err := baseDecodeType(f.data)
		d.period = t
		return err
	case 12:
		d.p.Period = int64(f.v)
	case 14:
		d.defaultT = int64(f.v)
	}
	return nil
}

type baseRawLabel struct{ key, str int64 }

func (d *baseDecoder) sample(b []byte) error {
	var s Sample
	var labels []baseRawLabel
	err := baseEachField(b, func(f baseField) error {
		switch f.num {
		case 1:
			vs, err := f.varints()
			s.LocationIDs = append(s.LocationIDs, vs...)
			return err
		case 2:
			vs, err := f.varints()
			for _, v := range vs {
				s.Values = append(s.Values, int64(v))
			}
			return err
		case 3:
			var l baseRawLabel
			err := baseEachField(f.data, func(lf baseField) error {
				switch lf.num {
				case 1:
					l.key = int64(lf.v)
				case 2:
					l.str = int64(lf.v)
				}
				return nil
			})
			labels = append(labels, l)
			return err
		}
		return nil
	})
	d.p.Samples = append(d.p.Samples, s)
	if len(labels) > 0 {
		d.deferLabels(len(d.p.Samples)-1, labels)
	}
	return err
}

func (d *baseDecoder) deferLabels(idx int, labels []baseRawLabel) {
	d.labelIdx = append(d.labelIdx, idx)
	d.labels = append(d.labels, labels)
}

func (d *baseDecoder) location(b []byte) error {
	var l Location
	err := baseEachField(b, func(f baseField) error {
		switch f.num {
		case 1:
			l.ID = f.v
		case 3:
			l.Address = f.v
		case 4:
			var ln Line
			err := baseEachField(f.data, func(lf baseField) error {
				switch lf.num {
				case 1:
					ln.FuncID = lf.v
				case 2:
					ln.Line = int64(lf.v)
				}
				return nil
			})
			l.Lines = append(l.Lines, ln)
			return err
		}
		return nil
	})
	d.p.Locations = append(d.p.Locations, &l)
	return err
}

func (d *baseDecoder) function(b []byte) error {
	var r baseRawFunc
	err := baseEachField(b, func(f baseField) error {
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
		return nil
	})
	d.funcs = append(d.funcs, r)
	return err
}

func (d *baseDecoder) str(i int64) string {
	if i < 0 || int(i) >= len(d.strs) {
		return ""
	}
	return d.strs[i]
}

func (d *baseDecoder) finish() (*Profile, error) {
	for _, t := range d.types {
		d.p.SampleTypes = append(d.p.SampleTypes, ValueType{d.str(t.typ), d.str(t.unit)})
	}
	d.p.PeriodType = ValueType{d.str(d.period.typ), d.str(d.period.unit)}
	d.p.DefaultSampleType = d.str(d.defaultT)
	for _, r := range d.funcs {
		d.p.Functions = append(d.p.Functions, &Function{ID: uint64(r.id), Name: d.str(r.name), File: d.str(r.file), StartLine: r.start})
	}
	for i, idx := range d.labelIdx {
		for _, l := range d.labels[i] {
			d.p.Samples[idx].Labels = append(d.p.Samples[idx].Labels, Label{d.str(l.key), d.str(l.str)})
		}
	}
	return &d.p, nil
}

// Top sums column col per function, sorted by flat then cum; a frame counts once per stack in Cum.
func baseTop(p *Profile, col int) []FuncStat {
	if col < 0 || col >= len(p.SampleTypes) {
		return nil
	}
	t := p.tables()
	acc := map[uint64]*FuncStat{}
	stat := func(id uint64) *FuncStat {
		s := acc[id]
		if s == nil {
			f := t.funcs[id]
			if f == nil {
				f = &Function{Name: fmt.Sprintf("func#%d", id)}
			}
			s = &FuncStat{Name: f.Name, File: f.File}
			acc[id] = s
		}
		return s
	}
	for _, s := range p.Samples {
		if col >= len(s.Values) || s.Values[col] == 0 {
			continue
		}
		v := s.Values[col]
		seen := map[uint64]bool{}
		for i, lid := range s.LocationIDs {
			loc := t.locs[lid]
			if loc == nil {
				continue
			}
			for j, ln := range loc.Lines {
				if i == 0 && j == 0 {
					stat(ln.FuncID).Flat += v
				}
				if !seen[ln.FuncID] {
					seen[ln.FuncID] = true
					if f := t.funcs[ln.FuncID]; f != nil && strings.Contains(f.Name, "."+ownerPrefix) {
						continue
					}
					stat(ln.FuncID).Cum += v
				}
			}
		}
	}
	out := make([]FuncStat, 0, len(acc))
	for _, s := range acc {
		out = append(out, *s)
	}
	slices.SortFunc(out, func(a, b FuncStat) int {
		return cmp.Or(cmp.Compare(b.Flat, a.Flat), cmp.Compare(b.Cum, a.Cum), strings.Compare(a.Name, b.Name))
	})
	return out
}

type baseEncoder struct{ b []byte }

func (e *baseEncoder) tag(num, wire int) { e.b = binary.AppendUvarint(e.b, uint64(num<<3|wire)) }

func (e *baseEncoder) uint(num int, v uint64) {
	if v == 0 {
		return
	}
	e.tag(num, wireVarint)
	e.b = binary.AppendUvarint(e.b, v)
}

func (e *baseEncoder) int(num int, v int64) { e.uint(num, uint64(v)) }

func (e *baseEncoder) bytes(num int, data []byte) {
	e.tag(num, wireBytes)
	e.b = binary.AppendUvarint(e.b, uint64(len(data)))
	e.b = append(e.b, data...)
}

func (e *baseEncoder) packed(num int, vs []uint64) {
	if len(vs) == 0 {
		return
	}
	var p []byte
	for _, v := range vs {
		p = binary.AppendUvarint(p, v)
	}
	e.bytes(num, p)
}

type baseStrtab struct {
	idx  map[string]int64
	list []string
}

func baseNewStrtab() *baseStrtab {
	return &baseStrtab{idx: map[string]int64{"": 0}, list: []string{""}}
}

func (s *baseStrtab) id(v string) int64 {
	if i, ok := s.idx[v]; ok {
		return i
	}
	i := int64(len(s.list))
	s.idx[v] = i
	s.list = append(s.list, v)
	return i
}

func (s *baseStrtab) valueType(t ValueType) []byte {
	var e baseEncoder
	e.int(1, s.id(t.Type))
	e.int(2, s.id(t.Unit))
	return e.b
}

func baseMarshal(p *Profile) []byte {
	st := baseNewStrtab()
	var e baseEncoder
	for _, t := range p.SampleTypes {
		e.bytes(1, st.valueType(t))
	}
	for _, s := range p.Samples {
		e.bytes(2, baseSampleBytes(s, st))
	}
	for _, l := range p.Locations {
		e.bytes(4, baseLocationBytes(l))
	}
	for _, f := range p.Functions {
		var fe baseEncoder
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
	var out baseEncoder
	out.b = e.b
	for _, s := range st.list {
		out.bytes(6, []byte(s))
	}
	return out.b
}

func baseSampleBytes(s Sample, st *baseStrtab) []byte {
	var e baseEncoder
	e.packed(1, s.LocationIDs)
	vs := make([]uint64, len(s.Values))
	for i, v := range s.Values {
		vs[i] = uint64(v)
	}
	e.packed(2, vs)
	for _, l := range s.Labels {
		var le baseEncoder
		le.int(1, st.id(l.Key))
		le.int(2, st.id(l.Str))
		e.bytes(3, le.b)
	}
	return e.b
}

func baseLocationBytes(l *Location) []byte {
	var e baseEncoder
	e.uint(1, l.ID)
	e.uint(3, l.Address)
	for _, ln := range l.Lines {
		var le baseEncoder
		le.uint(1, ln.FuncID)
		le.int(2, ln.Line)
		e.bytes(4, le.b)
	}
	return e.b
}

// Encode writes p as a gzip-compressed profile.proto that go tool pprof reads.
func baseEncode(p *Profile, w io.Writer) error {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write(baseMarshal(p)); err != nil {
		return fmt.Errorf("encode profile: %w", err)
	}
	if err := zw.Close(); err != nil {
		return fmt.Errorf("encode profile: %w", err)
	}
	_, err := w.Write(buf.Bytes())
	return err
}

// baseBuilder merges profiles into one with its own sample types, deduplicating functions and locations.
type baseBuilder struct {
	p     *Profile
	funcs map[funcKey]uint64
	locs  map[string]uint64
}

// baseNewBuilder starts an empty merged profile with the given value columns.
func baseNewBuilder(types []ValueType) *baseBuilder {
	return &baseBuilder{
		p:     &Profile{SampleTypes: types, PeriodType: ValueType{"cpu", "nanoseconds"}, Period: 10_000_000, DefaultSampleType: types[0].Type},
		funcs: map[funcKey]uint64{},
		locs:  map[string]uint64{},
	}
}

// Add copies the samples of src, mapping its column i to column dest[i] (-1 drops it) and tagging each sample with labels.
func (b *baseBuilder) Add(src *Profile, dest []int, labels []Label) {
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

func (b *baseBuilder) location(l *Location, t tables) uint64 {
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

func (b *baseBuilder) function(f *Function) uint64 {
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
func (b *baseBuilder) Profile() *Profile {
	baseFillStartLines(b.p)
	return b.p
}

func baseFillStartLines(p *Profile) {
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

func baseParseStableTime(output string) (p StableProcess) {
	for _, line := range strings.Split(output, "\n") {
		rest, ok := strings.CutPrefix(line, stableTimeMarker)
		if !ok {
			continue
		}
		f := strings.Fields(rest)
		if len(f) != 4 {
			continue
		}
		v := make([]int64, 4)
		for i := range f {
			v[i], _ = strconv.ParseInt(f[i], 10, 64)
		}
		p.InitMS, p.SettleMS, p.ReadMS, p.Passes = float64(v[0])/1000, float64(v[1])/1000, float64(v[2])/1000, int(v[3])
	}
	return p
}
