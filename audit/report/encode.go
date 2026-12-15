package report

import (
	"encoding"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"
)

const encodeChunk = 1 << 18

// WriteJSON writes r as the indented JSON document of the json format, with a trailing newline.
func WriteJSON(w io.Writer, r *Report) error {
	if err := EncodeIndented(w, r); err != nil {
		return fmt.Errorf("write json: %w", err)
	}
	return nil
}

// EncodeIndented writes v byte for byte as json.Encoder does with a two-space indent, in chunks and without a second formatting pass.
func EncodeIndented(w io.Writer, v any) error {
	rv := reflect.ValueOf(v)
	if !rv.IsValid() || !planOf(rv.Type()).finite(rv) {
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(v)
	}
	e := &indenter{w: w, b: make([]byte, 0, encodeChunk+encodeChunk/4)}
	e.value(planOf(rv.Type()), rv, 0)
	e.b = append(e.b, '\n')
	e.flush()
	return e.err
}

// MarshalIndented returns v as json.MarshalIndent(v, "", "  ") does.
func MarshalIndented(v any) ([]byte, error) {
	rv := reflect.ValueOf(v)
	if !rv.IsValid() || !planOf(rv.Type()).finite(rv) {
		return json.MarshalIndent(v, "", "  ")
	}
	e := &indenter{}
	e.value(planOf(rv.Type()), rv, 0)
	return e.b, e.err
}

// MarshalCompact returns v as json.Marshal(v) does.
func MarshalCompact(v any) ([]byte, error) {
	rv := reflect.ValueOf(v)
	if !rv.IsValid() || !planOf(rv.Type()).finite(rv) {
		return json.Marshal(v)
	}
	e := &indenter{compact: true}
	e.value(planOf(rv.Type()), rv, 0)
	return e.b, e.err
}

type typePlan struct {
	kind   reflect.Kind
	std    bool
	floats bool
	elem   *typePlan
	fields []fieldPlan
}

type fieldPlan struct {
	index int
	name  string
	omit  bool
	plan  *typePlan
}

var typePlans sync.Map

var (
	jsonMarshaler = reflect.TypeFor[json.Marshaler]()
	textMarshaler = reflect.TypeFor[encoding.TextMarshaler]()
)

func planOf(t reflect.Type) *typePlan {
	if p, ok := typePlans.Load(t); ok {
		return p.(*typePlan)
	}
	p := buildPlan(t, nil)
	typePlans.Store(t, p)
	return p
}

func buildPlan(t reflect.Type, outer []reflect.Type) *typePlan {
	std := &typePlan{std: true, floats: true}
	if pt := reflect.PointerTo(t); slices.Contains(outer, t) || pt.Implements(jsonMarshaler) || pt.Implements(textMarshaler) {
		return std
	}
	outer = append(slices.Clip(outer), t)
	p := &typePlan{kind: t.Kind()}
	switch t.Kind() {
	case reflect.String, reflect.Bool, reflect.Int, reflect.Int64:
	case reflect.Float64:
		p.floats = true
	case reflect.Pointer, reflect.Slice:
		if t.Elem().Kind() == reflect.Uint8 {
			return std
		}
		p.elem = buildPlan(t.Elem(), outer)
		p.floats = p.elem.floats
	case reflect.Struct:
		for i := range t.NumField() {
			f := t.Field(i)
			name, opts, _ := strings.Cut(f.Tag.Get("json"), ",")
			if f.Anonymous || !f.IsExported() || name == "" || name == "-" || (opts != "" && opts != "omitempty") {
				return std
			}
			fp := fieldPlan{index: i, name: string(AppendQuoted(nil, name)), omit: opts != "", plan: buildPlan(f.Type, outer)}
			p.fields = append(p.fields, fp)
			p.floats = p.floats || fp.plan.floats
		}
	default:
		return std
	}
	return p
}

func (p *typePlan) finite(v reflect.Value) bool {
	switch {
	case !p.floats:
		return true
	case p.std:
		_, err := json.Marshal(v.Interface())
		return err == nil
	}
	switch p.kind {
	case reflect.Float64:
		return !math.IsNaN(v.Float()) && !math.IsInf(v.Float(), 0)
	case reflect.Pointer:
		return v.IsNil() || p.elem.finite(v.Elem())
	case reflect.Slice:
		for i := range v.Len() {
			if !p.elem.finite(v.Index(i)) {
				return false
			}
		}
	case reflect.Struct:
		for i := range p.fields {
			if !p.fields[i].plan.finite(v.Field(p.fields[i].index)) {
				return false
			}
		}
	}
	return true
}

type indenter struct {
	w       io.Writer
	b       []byte
	err     error
	compact bool
}

func (e *indenter) flush() {
	if e.err == nil {
		_, e.err = e.w.Write(e.b)
	}
	e.b = e.b[:0]
}

const indentation = "\n                                                                "

func (e *indenter) line(depth int) {
	if e.compact {
		return
	}
	if n := 1 + 2*depth; n <= len(indentation) {
		e.b = append(e.b, indentation[:n]...)
		return
	}
	e.b = append(e.b, '\n')
	for range depth {
		e.b = append(e.b, ' ', ' ')
	}
}

func (e *indenter) value(p *typePlan, v reflect.Value, depth int) {
	if p.std {
		e.standard(v, depth)
		return
	}
	switch p.kind {
	case reflect.String:
		e.b = AppendQuoted(e.b, v.String())
	case reflect.Bool:
		e.b = strconv.AppendBool(e.b, v.Bool())
	case reflect.Int, reflect.Int64:
		e.b = strconv.AppendInt(e.b, v.Int(), 10)
	case reflect.Float64:
		e.standard(v, depth)
	case reflect.Pointer:
		if v.IsNil() {
			e.b = append(e.b, "null"...)
			return
		}
		e.value(p.elem, v.Elem(), depth)
	case reflect.Slice:
		e.list(p, v, depth)
	case reflect.Struct:
		e.object(p, v, depth)
	}
}

func (e *indenter) list(p *typePlan, v reflect.Value, depth int) {
	if v.IsNil() {
		e.b = append(e.b, "null"...)
		return
	}
	n := v.Len()
	if n == 0 {
		e.b = append(e.b, "[]"...)
		return
	}
	e.b = append(e.b, '[')
	for i := range n {
		if i > 0 {
			e.b = append(e.b, ',')
		}
		e.line(depth + 1)
		e.value(p.elem, v.Index(i), depth+1)
		if e.w != nil && len(e.b) >= encodeChunk {
			e.flush()
		}
	}
	e.line(depth)
	e.b = append(e.b, ']')
}

func (e *indenter) object(p *typePlan, v reflect.Value, depth int) {
	e.b = append(e.b, '{')
	some := false
	for i := range p.fields {
		f := &p.fields[i]
		fv := v.Field(f.index)
		if f.omit && emptyJSON(fv) {
			continue
		}
		if some {
			e.b = append(e.b, ',')
		}
		some = true
		e.line(depth + 1)
		e.b = append(append(e.b, f.name...), ':')
		if !e.compact {
			e.b = append(e.b, ' ')
		}
		e.value(f.plan, fv, depth+1)
	}
	if some {
		e.line(depth)
	}
	e.b = append(e.b, '}')
}

func (e *indenter) standard(v reflect.Value, depth int) {
	var raw []byte
	var err error
	if e.compact {
		raw, err = json.Marshal(v.Interface())
	} else {
		raw, err = json.MarshalIndent(v.Interface(), strings.Repeat("  ", depth), "  ")
	}
	if err != nil && e.err == nil {
		e.err = err
	}
	e.b = append(e.b, raw...)
}

func emptyJSON(v reflect.Value) bool {
	switch v.Kind() {
	case reflect.Array, reflect.Map, reflect.Slice, reflect.String:
		return v.Len() == 0
	case reflect.Struct:
		return false
	}
	return v.IsZero()
}

var plainByte = func() (t [256]bool) {
	for c := ' '; c < utf8.RuneSelf; c++ {
		t[c] = !strings.ContainsRune("\"\\<>&", c)
	}
	return t
}()

// AppendQuoted appends s to b as the JSON string json.Marshal writes, quotes included.
func AppendQuoted(b []byte, s string) []byte {
	const hex = "0123456789abcdef"
	b = append(b, '"')
	start := 0
	for i := 0; i < len(s); {
		c := s[i]
		if plainByte[c] {
			i++
			continue
		}
		if c < utf8.RuneSelf {
			b = append(b, s[start:i]...)
			switch c {
			case '"', '\\':
				b = append(b, '\\', c)
			case '\b':
				b = append(b, '\\', 'b')
			case '\f':
				b = append(b, '\\', 'f')
			case '\n':
				b = append(b, '\\', 'n')
			case '\r':
				b = append(b, '\\', 'r')
			case '\t':
				b = append(b, '\\', 't')
			default:
				b = append(b, '\\', 'u', '0', '0', hex[c>>4], hex[c&15])
			}
			i++
			start = i
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == utf8.RuneError && size == 1:
			b = append(append(b, s[start:i]...), `�`...)
			start = i + size
		case r == '\u2028' || r == '\u2029':
			b = append(append(b, s[start:i]...), `\u202`...)
			b = append(b, hex[r&15])
			start = i + size
		}
		i += size
	}
	return append(append(b, s[start:]...), '"')
}
