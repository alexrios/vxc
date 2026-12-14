package native_test

import (
	"encoding/gob"
	"reflect"
	"testing"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typed/native"
)

func hasUnorderedMap(t reflect.Type, seen map[reflect.Type]bool) bool {
	if seen[t] {
		return false
	}
	seen[t] = true
	encoder := reflect.TypeFor[gob.GobEncoder]()
	if t.Implements(encoder) || reflect.PointerTo(t).Implements(encoder) {
		return false
	}
	switch t.Kind() {
	case reflect.Map:
		return true
	case reflect.Pointer, reflect.Slice, reflect.Array:
		return hasUnorderedMap(t.Elem(), seen)
	case reflect.Struct:
		for i := range t.NumField() {
			if hasUnorderedMap(t.Field(i).Type, seen) {
				return true
			}
		}
	}
	return false
}

func TestNativeFactTypesEncodeDeterministically(t *testing.T) {
	for _, a := range native.Checks {
		checkFactEncoding(t, a)
	}
	for _, l := range native.Linters {
		checkFactEncoding(t, l.Analyzer)
	}
}

func checkFactEncoding(t *testing.T, a *analysis.Analyzer) {
	t.Helper()
	for _, f := range a.FactTypes {
		if hasUnorderedMap(reflect.TypeOf(f), map[reflect.Type]bool{}) {
			t.Errorf("%s: fact %T holds a map gob encodes in random order; implement GobEncoder with sorted output", a.Name, f)
		}
	}
}
