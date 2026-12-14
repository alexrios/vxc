package prof

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"fmt"
	"io"
	"slices"
	"strings"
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

func decodeType(b []byte) (rawType, error) {
	var t rawType
	err := eachField(b, func(f field) error {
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
func Decode(data []byte) (*Profile, error) {
	if len(data) >= 2 && data[0] == 0x1f && data[1] == 0x8b {
		zr, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("profile gzip: %w", err)
		}
		if data, err = io.ReadAll(zr); err != nil {
			return nil, fmt.Errorf("profile gzip: %w", err)
		}
	}
	d := &decoder{}
	if err := eachField(data, d.field); err != nil {
		return nil, err
	}
	return d.finish()
}

type decoder struct {
	p        Profile
	strs     []string
	types    []rawType
	period   rawType
	defaultT int64
	funcs    []rawFunc
	labelIdx []int
	labels   [][]rawLabel
}

type rawFunc struct {
	id, name, file, start int64
}

func (d *decoder) field(f field) error {
	switch f.num {
	case 1:
		t, err := decodeType(f.data)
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
		t, err := decodeType(f.data)
		d.period = t
		return err
	case 12:
		d.p.Period = int64(f.v)
	case 14:
		d.defaultT = int64(f.v)
	}
	return nil
}

type rawLabel struct{ key, str int64 }

func (d *decoder) sample(b []byte) error {
	var s Sample
	var labels []rawLabel
	err := eachField(b, func(f field) error {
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
			var l rawLabel
			err := eachField(f.data, func(lf field) error {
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

func (d *decoder) deferLabels(idx int, labels []rawLabel) {
	d.labelIdx = append(d.labelIdx, idx)
	d.labels = append(d.labels, labels)
}

func (d *decoder) location(b []byte) error {
	var l Location
	err := eachField(b, func(f field) error {
		switch f.num {
		case 1:
			l.ID = f.v
		case 3:
			l.Address = f.v
		case 4:
			var ln Line
			err := eachField(f.data, func(lf field) error {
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

func (d *decoder) function(b []byte) error {
	var r rawFunc
	err := eachField(b, func(f field) error {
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

func (d *decoder) str(i int64) string {
	if i < 0 || int(i) >= len(d.strs) {
		return ""
	}
	return d.strs[i]
}

func (d *decoder) finish() (*Profile, error) {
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

// Top sums column col per function, sorted by flat then cum; a frame counts once per stack in Cum.
func (p *Profile) Top(col int) []FuncStat {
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
