package report

import (
	"encoding/json"
	"reflect"
	"strconv"
	"strings"
	"unicode/utf8"
)

// unmarshal is json.Unmarshal with a direct path for the documents the writers here produce: known keys, once each, in plain JSON.
// Anything else, an error included, is left to the standard decoder.
func unmarshal[T any](data []byte, into *T) error {
	var fresh T
	d := &decoder{s: string(data)}
	if utf8.ValidString(d.s) && d.value(planOf(reflect.TypeFor[T]()), reflect.ValueOf(&fresh).Elem()) && d.end() {
		*into = fresh
		return nil
	}
	return json.Unmarshal(data, into)
}

type decoder struct {
	s string
	i int
}

func (d *decoder) space() {
	for d.i < len(d.s) && (d.s[d.i] == ' ' || d.s[d.i] == '\n' || d.s[d.i] == '\t' || d.s[d.i] == '\r') {
		d.i++
	}
}

func (d *decoder) end() bool {
	d.space()
	return d.i == len(d.s)
}

func (d *decoder) take(c byte) bool {
	d.space()
	if d.i < len(d.s) && d.s[d.i] == c {
		d.i++
		return true
	}
	return false
}

func (d *decoder) word(w string) bool {
	d.space()
	if strings.HasPrefix(d.s[d.i:], w) {
		d.i += len(w)
		return true
	}
	return false
}

func (d *decoder) value(p *typePlan, v reflect.Value) bool {
	if p.std {
		return false
	}
	switch p.kind {
	case reflect.String:
		s, ok := d.text()
		v.SetString(s)
		return ok
	case reflect.Bool:
		on := d.word("true")
		v.SetBool(on)
		return on || d.word("false")
	case reflect.Int, reflect.Int64:
		n, ok := d.integer()
		v.SetInt(n)
		return ok
	case reflect.Float64:
		return d.float(v)
	case reflect.Pointer:
		if d.word("null") {
			return true
		}
		v.Set(reflect.New(v.Type().Elem()))
		return d.value(p.elem, v.Elem())
	case reflect.Slice:
		return d.word("null") || d.list(p, v)
	case reflect.Struct:
		return d.object(p, v)
	}
	return false
}

func (d *decoder) text() (string, bool) {
	if !d.take('"') {
		return "", false
	}
	start := d.i
	for d.i < len(d.s) {
		switch c := d.s[d.i]; {
		case c == '"':
			d.i++
			return d.s[start : d.i-1], true
		case c == '\\':
			return d.escaped(start)
		case c < ' ':
			return "", false
		}
		d.i++
	}
	return "", false
}

func (d *decoder) escaped(start int) (string, bool) {
	for d.i < len(d.s) && d.s[d.i] != '"' {
		if d.s[d.i] == '\\' {
			d.i++
		}
		d.i++
	}
	if d.i >= len(d.s) {
		return "", false
	}
	d.i++
	var s string
	err := json.Unmarshal([]byte(d.s[start-1:d.i]), &s)
	return s, err == nil
}

func (d *decoder) integer() (int64, bool) {
	d.space()
	start := d.i
	if d.i < len(d.s) && d.s[d.i] == '-' {
		d.i++
	}
	digits := d.i
	for d.i < len(d.s) && d.s[d.i]-'0' < 10 {
		d.i++
	}
	if d.i == len(d.s) || d.i == digits || (d.s[digits] == '0' && d.i > start+1) || strings.IndexByte(".eE", d.s[d.i]) >= 0 {
		return 0, false
	}
	n, err := strconv.ParseInt(d.s[start:d.i], 10, 64)
	return n, err == nil
}

func (d *decoder) float(v reflect.Value) bool {
	d.space()
	start := d.i
	for d.i < len(d.s) && strings.IndexByte("+-.0123456789eE", d.s[d.i]) >= 0 {
		d.i++
	}
	var f float64
	err := json.Unmarshal([]byte(d.s[start:d.i]), &f)
	v.SetFloat(f)
	return err == nil
}

const (
	firstElements = 4
	sampled       = 64
)

func (d *decoder) list(p *typePlan, v reflect.Value) bool {
	if !d.take('[') {
		return false
	}
	start, n, list := d.i, 0, reflect.MakeSlice(v.Type(), 0, 0)
	for !d.take(']') {
		if n > 0 && !d.take(',') {
			return false
		}
		if n == list.Cap() {
			more := max(n, firstElements)
			if n >= sampled {
				more = min((len(d.s)-d.i)/max((d.i-start)/n, 1)+1, 4*n)
			}
			grown := reflect.MakeSlice(v.Type(), n, n+more)
			reflect.Copy(grown, list)
			list = grown
		}
		list = list.Slice(0, n+1)
		if !d.value(p.elem, list.Index(n)) {
			return false
		}
		n++
	}
	v.Set(list)
	return true
}

func (d *decoder) object(p *typePlan, v reflect.Value) bool {
	if !d.take('{') || len(p.fields) > 64 {
		return false
	}
	var seen uint64
	next := 0
	for first := true; !d.take('}'); first = false {
		if !first && !d.take(',') {
			return false
		}
		name, ok := d.text()
		if !ok || !d.take(':') {
			return false
		}
		at := p.field(name, next)
		if at < 0 || seen&(1<<at) != 0 {
			return false
		}
		seen |= 1 << at
		next = at + 1
		if f := &p.fields[at]; !d.value(f.plan, v.Field(f.index)) {
			return false
		}
	}
	return true
}

func (p *typePlan) field(name string, from int) int {
	for k := range p.fields {
		i := from + k
		if i >= len(p.fields) {
			i -= len(p.fields)
		}
		if q := p.fields[i].name; q[1:len(q)-1] == name {
			return i
		}
	}
	return -1
}
