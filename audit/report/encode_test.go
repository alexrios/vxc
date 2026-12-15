package report

import (
	"bytes"
	"encoding/json"
	"math"
	"math/rand/v2"
	"reflect"
	"testing"
)

type loud string

func (l loud) MarshalText() ([]byte, error) { return []byte("<" + string(l) + ">"), nil }

type encodeFiller struct {
	r    *rand.Rand
	fill float64
}

func (f encodeFiller) text() string {
	pieces := []string{"", "plain", "a b", "<", ">", "&", "\"", "\\", "\n", "\r", "\t", "\b", "\f", "\x00", "\x1f", "\x7f", "é", "漢", "😀", "\u2028", "\u2029", "‧", "\xff", "\xc3", "\xe6\xbc", "�", "'", "/"}
	s := ""
	for range f.r.IntN(4) {
		s += pieces[f.r.IntN(len(pieces))]
	}
	return s
}

func (f encodeFiller) set(v reflect.Value, depth int) {
	if f.r.Float64() > f.fill {
		return
	}
	switch v.Kind() {
	case reflect.String:
		v.SetString(f.text())
	case reflect.Bool:
		v.SetBool(f.r.IntN(2) == 0)
	case reflect.Int, reflect.Int64:
		v.SetInt([]int64{0, 1, -1, 42, math.MaxInt64, math.MinInt64}[f.r.IntN(6)])
	case reflect.Float64:
		v.SetFloat([]float64{0, math.Copysign(0, -1), 0.1, 1e-7, 1e21, 1e20, -2.5, 100, math.MaxFloat64, math.SmallestNonzeroFloat64}[f.r.IntN(10)])
	case reflect.Pointer:
		v.Set(reflect.New(v.Type().Elem()))
		f.set(v.Elem(), depth+1)
	case reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), f.r.IntN(4), 8))
		for i := range v.Len() {
			f.set(v.Index(i), depth+1)
		}
	case reflect.Map:
		v.Set(reflect.MakeMap(v.Type()))
		for range f.r.IntN(3) {
			v.SetMapIndex(reflect.ValueOf(f.text()), reflect.ValueOf(f.text()))
		}
	case reflect.Struct:
		for i := range v.NumField() {
			f.set(v.Field(i), depth+1)
		}
	}
}

func standardIndented(t *testing.T, v any) string {
	t.Helper()
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestEncodeIndentedEqualsTheStandardEncoder(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	for _, sample := range []any{Report{}, sarifLog{}, Task{}, TestRun{}, PerfProof{}, map[string]string{}, struct{ A, B string }{}, struct {
		L []loud `json:"l"`
		B []byte `json:"b"`
		U uint8  `json:"u"`
	}{}} {
		typ := reflect.TypeOf(sample)
		for round := range 400 {
			v := reflect.New(typ)
			encodeFiller{r, float64(round%5) / 4}.set(v.Elem(), 0)
			for _, in := range []any{v.Interface(), v.Elem().Interface()} {
				want := standardIndented(t, in)
				var got bytes.Buffer
				if err := EncodeIndented(&got, in); err != nil || got.String() != want {
					t.Fatalf("%s: %v\n got %s\nwant %s", typ, err, got.String(), want)
				}
				raw, err := MarshalIndented(in)
				if err != nil || string(raw)+"\n" != want {
					t.Fatalf("%s: %v\n got %s\nwant %s", typ, err, raw, want)
				}
				std, stdErr := json.Marshal(in)
				compact, err := MarshalCompact(in)
				if err != nil || stdErr != nil || !bytes.Equal(compact, std) {
					t.Fatalf("%s: %v %v\n got %s\nwant %s", typ, err, stdErr, compact, std)
				}
			}
		}
	}
}

func TestEncodeIndentedFlushesLargeReportsUnchanged(t *testing.T) {
	rep := &Report{Mutation: &Mutation{}}
	for i := range 4000 {
		rep.Mutation.Mutants = append(rep.Mutation.Mutants, Mutant{ID: i, Key: "k", Covering: []string{"TestA", "Test<B>"}, Fix: &Fix{Prompt: "say \"why\""}})
	}
	var got bytes.Buffer
	if err := WriteJSON(&got, rep); err != nil || got.String() != standardIndented(t, rep) {
		t.Fatalf("%v: %d bytes differ from the standard encoder", err, got.Len())
	}
}

func TestEncodeIndentedFailsAsTheStandardEncoderDoes(t *testing.T) {
	rep := &Report{Summary: Summary{MutationScore: math.NaN()}}
	var got, std bytes.Buffer
	enc := json.NewEncoder(&std)
	enc.SetIndent("", "  ")
	want := enc.Encode(rep)
	if err := EncodeIndented(&got, rep); err == nil || err.Error() != want.Error() || got.Len() != std.Len() {
		t.Fatalf("error %v, want %v; %d bytes written", err, want, got.Len())
	}
}

func TestEveryReportFieldTakesTheDirectPath(t *testing.T) {
	var walk func(p *typePlan, path string)
	walk = func(p *typePlan, path string) {
		if p.std {
			t.Errorf("%s falls back to encoding/json", path)
		}
		if p.elem != nil {
			walk(p.elem, path+"[]")
		}
		for _, f := range p.fields {
			walk(f.plan, path+"."+f.name)
		}
	}
	walk(planOf(reflect.TypeFor[Report]()), "Report")
}
