package prof

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"reflect"
	"runtime"
	"runtime/pprof"
	"slices"
	"strings"
	"testing"
)

func sortedTies(s []FuncStat) []FuncStat {
	s = slices.Clone(s)
	slices.SortStableFunc(s, func(a, b FuncStat) int {
		if a.Flat != b.Flat || a.Cum != b.Cum || a.Name != b.Name {
			return 0
		}
		return strings.Compare(a.File, b.File)
	})
	return s
}

func tiesOnly(s []FuncStat) error {
	for i := 1; i < len(s); i++ {
		a, b := s[i-1], s[i]
		if cmp.Or(cmp.Compare(b.Flat, a.Flat), cmp.Compare(b.Cum, a.Cum), strings.Compare(a.Name, b.Name)) > 0 {
			return fmt.Errorf("%+v sorts before %+v", a, b)
		}
	}
	return nil
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func sameAsBase(data []byte) error {
	was, baseErr := baseDecode(data)
	now, err := Decode(data)
	if errText(baseErr) != errText(err) {
		return fmt.Errorf("error %q, base %q", errText(err), errText(baseErr))
	}
	if !reflect.DeepEqual(was, now) {
		return fmt.Errorf("decoded\n%+v\nbase\n%+v", now, was)
	}
	if err != nil {
		return nil
	}
	return sameUseAsBase(now)
}

func sameUseAsBase(p *Profile) error {
	for col := -1; col <= len(p.SampleTypes); col++ {
		was, now := baseTop(p, col), p.Top(col)
		if err := tiesOnly(now); err != nil {
			return err
		}
		if !reflect.DeepEqual(sortedTies(was), sortedTies(now)) {
			return fmt.Errorf("top %d\n%+v\nbase\n%+v", col, now, was)
		}
	}
	if was, now := baseMarshal(p), p.marshal(); !bytes.Equal(was, now) {
		return fmt.Errorf("encoded %x, base %x", now, was)
	}
	types := []ValueType{{"cpu", "nanoseconds"}, {"other", "count"}}
	dest := make([]int, len(p.SampleTypes))
	for i := range dest {
		dest[i] = i%3 - 1
	}
	was, now := baseNewBuilder(types), NewBuilder(types)
	parts := p.SplitByLabel("test")
	names := make([]string, 0, len(parts))
	for name := range parts {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		for _, q := range []*Profile{parts[name], p, {}, parts[name]} {
			was.Add(q, dest, []Label{{"test", name}})
			now.Add(q, dest, []Label{{"test", name}})
		}
	}
	a, b := was.Profile(), now.Profile()
	if !reflect.DeepEqual(a, b) {
		return fmt.Errorf("merged\n%+v\nbase\n%+v", b, a)
	}
	var ea, eb bytes.Buffer
	if err := baseEncode(a, &ea); err != nil {
		return err
	}
	if err := b.Encode(&eb); err != nil {
		return err
	}
	if !bytes.Equal(ea.Bytes(), eb.Bytes()) {
		return fmt.Errorf("gzip bytes differ: %d, base %d", eb.Len(), ea.Len())
	}
	return nil
}

func randomProfile(r *rand.Rand) *Profile {
	value := func() int64 {
		switch r.IntN(6) {
		case 0:
			return 0
		case 1:
			return -int64(r.Uint64() >> (1 + r.IntN(63)))
		case 2:
			return math.MaxInt64
		}
		return int64(r.Uint64() >> (1 + r.IntN(63)))
	}
	id := func(n int) uint64 {
		switch r.IntN(12) {
		case 0:
			return r.Uint64()
		case 1:
			return 0
		}
		return uint64(r.IntN(n + 2))
	}
	names := []string{"", "main.main", "p.vxprofOwner_TestA", "runtime.mallocgc", "p.(*T[...]).M", "p.init", "p.\xff", strings.Repeat("long", 60)}
	p := &Profile{TimeNanos: value(), DurationNanos: value(), Period: value(), DefaultSampleType: names[r.IntN(len(names))]}
	for range r.IntN(4) {
		p.SampleTypes = append(p.SampleTypes, ValueType{names[r.IntN(len(names))], "count"})
	}
	dense := r.IntN(3) > 0
	nf, nl := r.IntN(12), r.IntN(20)
	for i := range nf {
		f := &Function{ID: uint64(i + 1), Name: names[r.IntN(len(names))], File: names[r.IntN(len(names))], StartLine: value()}
		if !dense {
			f.ID = id(nf)
		}
		p.Functions = append(p.Functions, f)
	}
	for i := range nl {
		l := &Location{ID: uint64(i + 1), Address: uint64(value()) % 5}
		if !dense {
			l.ID = id(nl)
		}
		for range r.IntN(4) {
			l.Lines = append(l.Lines, Line{FuncID: id(nf), Line: value() % 9})
		}
		p.Locations = append(p.Locations, l)
	}
	for range r.IntN(30) {
		var s Sample
		for range r.IntN(150 / (1 + r.IntN(30))) {
			s.LocationIDs = append(s.LocationIDs, id(nl))
		}
		for range max(0, len(p.SampleTypes)+r.IntN(3)-1) {
			s.Values = append(s.Values, value())
		}
		for range r.IntN(3) {
			s.Labels = append(s.Labels, Label{[]string{"test", "k", ""}[r.IntN(3)], names[r.IntN(len(names))]})
		}
		p.Samples = append(p.Samples, s)
	}
	return p
}

func gz(tb testing.TB, data []byte) []byte {
	tb.Helper()
	var b bytes.Buffer
	zw := gzip.NewWriter(&b)
	if _, err := zw.Write(data); err != nil {
		tb.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		tb.Fatal(err)
	}
	return b.Bytes()
}

func inflated(data []byte) []byte {
	zr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return data
	}
	raw, err := io.ReadAll(zr)
	if err != nil {
		return nil
	}
	return raw
}

func oddWire() []byte {
	var e encoder
	e.string(6, "")
	e.string(6, "cpu")
	e.string(6, "ns")
	at := e.open(1)
	e.int(1, 1)
	e.int(2, 2)
	e.close(at)
	at = e.open(2)
	e.uint(1, 1)
	packed(&e, 1, []uint64{2, math.MaxUint64, 300})
	e.uint(1, 7)
	e.tag(1, wireFixed64)
	e.b = append(e.b, 1, 2, 3, 4, 5, 6, 7, 8)
	e.string(1, "")
	e.int(2, -5)
	packed(&e, 2, []int64{-1, math.MinInt64, 4})
	lab := e.open(3)
	e.int(1, 1)
	e.int(3, 512)
	e.int(4, 2)
	e.close(lab)
	e.string(99, "unknown")
	e.close(at)
	e.string(3, "mapping")
	e.tag(6, wireVarint)
	e.b = append(e.b, 5)
	e.tag(15, wireFixed32)
	e.b = append(e.b, 1, 2, 3, 4)
	e.tag(2, wireVarint)
	e.b = append(e.b, 9)
	return e.b
}

func runtimeProfiles(tb testing.TB) [][]byte {
	tb.Helper()
	var out [][]byte
	var cpu bytes.Buffer
	if err := pprof.StartCPUProfile(&cpu); err == nil {
		pprof.Do(tb.Context(), pprof.Labels("test", "TestA", "k", "v"), func(context.Context) {
			for i := range 300_000 {
				_ = fmt.Sprint(i, float64(i))
			}
		})
		pprof.StopCPUProfile()
		out = append(out, cpu.Bytes())
	}
	runtime.GC()
	for _, p := range pprof.Profiles() {
		var b bytes.Buffer
		if err := p.WriteTo(&b, 0); err != nil {
			tb.Fatal(err)
		}
		out = append(out, b.Bytes())
	}
	return out
}

func paritySeeds(tb testing.TB) [][]byte {
	tb.Helper()
	r := rand.New(rand.NewPCG(7, 9))
	seeds := append(runtimeProfiles(tb), nil, []byte{0x1f, 0x8b}, []byte{0x1f, 0x8b, 8, 0}, oddWire(), gz(tb, oddWire()), gz(tb, nil))
	for _, n := range []int{1, 9, 10, 11} {
		seeds = append(seeds, append(append([]byte{0x48}, bytes.Repeat([]byte{0xff}, n)...), 1), append(append([]byte{0x12, byte(n + 3), 0x0a, byte(n + 1)}, bytes.Repeat([]byte{0x80}, n)...), 1))
	}
	for range 40 {
		raw := baseMarshal(randomProfile(r))
		seeds = append(seeds, raw, gz(tb, raw), append(slices.Clone(gz(tb, raw)), gz(tb, raw)...))
	}
	return seeds
}

func damage(r *rand.Rand, data []byte) []byte {
	b := slices.Clone(data)
	for range 1 + r.IntN(4) {
		if len(b) == 0 {
			return b
		}
		i := r.IntN(len(b))
		switch r.IntN(5) {
		case 0:
			b = b[:i]
		case 1:
			b[i] ^= 1 << r.IntN(8)
		case 2:
			b[i] = byte(r.Uint32())
		case 3:
			b = slices.Insert(b, i, bytes.Repeat([]byte{byte(r.Uint32())}, 1+r.IntN(12))...)
		case 4:
			b = slices.Delete(b, i, min(len(b), i+1+r.IntN(12)))
		}
	}
	return b
}

func TestProfileMatchesBaseOnValidTruncatedAndCorruptInput(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	accepted, rejected := 0, 0
	check := func(data []byte) {
		if err := sameAsBase(data); err != nil {
			t.Fatalf("input %x: %v", data, err)
		}
		if _, err := Decode(data); err != nil {
			rejected++
		} else {
			accepted++
		}
	}
	for _, seed := range paritySeeds(t) {
		check(seed)
		if len(seed) > 0 && len(seed) < 400 {
			for i := range seed {
				check(seed[:i])
			}
		}
		for range 5 {
			check(damage(r, seed))
		}
		for raw := inflated(seed); len(raw) > 0 && len(raw) < 20_000; raw = raw[:len(raw)*3/4] {
			for range 5 {
				check(damage(r, raw))
			}
		}
	}
	if accepted < 500 || rejected < 500 {
		t.Fatalf("accepted %d rejected %d: the corpus is one-sided", accepted, rejected)
	}
}

func TestProfileMatchesBaseOnRandomProfiles(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	for range 300 {
		p := randomProfile(r)
		if err := sameUseAsBase(p); err != nil {
			t.Fatal(err)
		}
		if err := sameAsBase(baseMarshal(p)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestProfileMatchesBaseOnALargeProfile(t *testing.T) {
	p := syntheticProfile(5000, 900, 20)
	if err := sameAsBase(gz(t, baseMarshal(p))); err != nil {
		t.Fatal(err)
	}
}

func FuzzProfileMatchesBase(f *testing.F) {
	for _, s := range paritySeeds(f) {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		if err := sameAsBase(data); err != nil {
			t.Fatal(err)
		}
	})
}

func TestStableTimesMatchBase(t *testing.T) {
	r := rand.New(rand.NewPCG(8, 8))
	parts := []string{stableTimeMarker, "\n", "1 2 3 4", "17", " ", "x", "-3 9999999999999999999 1 2", "\r", "", "PASS"}
	for range 20_000 {
		var b strings.Builder
		for range r.IntN(14) {
			b.WriteString(parts[r.IntN(len(parts))])
		}
		if got, want := parseStableTime(b.String()), baseParseStableTime(b.String()); got != want {
			t.Fatalf("parseStableTime(%q) = %+v, base %+v", b.String(), got, want)
		}
	}
}
