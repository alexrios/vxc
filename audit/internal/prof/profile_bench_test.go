package prof

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"math/rand/v2"
	"sync"
	"testing"
)

const benchSamples = 100_000

func syntheticProfile(samples, funcs, tests int) *Profile {
	r := rand.New(rand.NewPCG(1, 2))
	p := &Profile{
		SampleTypes:   []ValueType{{"samples", "count"}, {"cpu", "nanoseconds"}},
		PeriodType:    ValueType{"cpu", "nanoseconds"},
		Period:        10_000_000,
		TimeNanos:     1_700_000_000_000_000_000,
		DurationNanos: 30_000_000_000,
	}
	for i := range funcs {
		p.Functions = append(p.Functions, &Function{
			ID:        uint64(i + 1),
			Name:      fmt.Sprintf("example.com/module/pkg%d/internal/deep.(*Receiver%d).Method%d", i%97, i%13, i),
			File:      fmt.Sprintf("/home/user/go/src/example.com/module/pkg%d/internal/deep/file%d.go", i%97, i%701),
			StartLine: int64(10 + i%900),
		})
	}
	for i := range funcs * 2 {
		l := &Location{ID: uint64(i + 1), Address: 0x400000 + uint64(i)*37}
		for j := range 1 + i%4/2 {
			l.Lines = append(l.Lines, Line{FuncID: uint64(1 + (i+j*7)%funcs), Line: int64(20 + i%1500)})
		}
		p.Locations = append(p.Locations, l)
	}
	for range samples {
		n := 4 + r.IntN(36)
		ids := make([]uint64, n)
		for i := range ids {
			ids[i] = uint64(1 + min(r.IntN(len(p.Locations)), r.IntN(len(p.Locations))))
		}
		c := int64(1 + r.IntN(4))
		s := Sample{LocationIDs: ids, Values: []int64{c, c * 10_000_000}}
		if t := r.IntN(tests + tests/4 + 1); t < tests {
			s.Labels = []Label{{labelKey, fmt.Sprintf("TestNumber%d", t)}}
		}
		p.Samples = append(p.Samples, s)
	}
	return p
}

var benchInput = sync.OnceValue(func() (in struct {
	p       *Profile
	raw, gz []byte
}) {
	in.p = syntheticProfile(benchSamples, 6000, 300)
	in.raw = baseMarshal(in.p)
	var b bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&b, gzip.BestSpeed)
	_, _ = zw.Write(in.raw)
	_ = zw.Close()
	in.gz = b.Bytes()
	return in
})

func benchBoth(b *testing.B, old, now func()) {
	for _, v := range []struct {
		name string
		fn   func()
	}{{"v=old", old}, {"v=new", now}} {
		b.Run(v.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				v.fn()
			}
		})
	}
}

func BenchmarkProfileDecodeRaw(b *testing.B) {
	in := benchInput()
	benchBoth(b, func() { _, _ = baseDecode(in.raw) }, func() { _, _ = Decode(in.raw) })
}

func BenchmarkProfileDecodeGzip(b *testing.B) {
	in := benchInput()
	benchBoth(b, func() { _, _ = baseDecode(in.gz) }, func() { _, _ = Decode(in.gz) })
}

func BenchmarkProfileDecodeSmall(b *testing.B) {
	raw := baseMarshal(syntheticProfile(60, 300, 5))
	var z bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&z, gzip.BestSpeed)
	_, _ = zw.Write(raw)
	_ = zw.Close()
	benchBoth(b, func() { _, _ = baseDecode(z.Bytes()) }, func() { _, _ = Decode(z.Bytes()) })
}

func BenchmarkProfileTop(b *testing.B) {
	in := benchInput()
	benchBoth(b, func() { baseTop(in.p, 1) }, func() { in.p.Top(1) })
}

func BenchmarkProfileTopPerTest(b *testing.B) {
	parts := benchInput().p.SplitByLabel(labelKey)
	benchBoth(b, func() {
		for _, p := range parts {
			baseTop(p, 1)
		}
	}, func() {
		for _, p := range parts {
			p.Top(1)
		}
	})
}

var mergedTypes = []ValueType{{"cpu", "nanoseconds"}, {"alloc_space", "bytes"}}

func BenchmarkProfileMerge(b *testing.B) {
	parts := benchInput().p.SplitByLabel(labelKey)
	benchBoth(b, func() {
		m := baseNewBuilder(mergedTypes)
		for name, p := range parts {
			m.Add(p, []int{-1, 0}, []Label{{"test", name}})
		}
		m.Profile()
	}, func() {
		m := NewBuilder(mergedTypes)
		for name, p := range parts {
			m.Add(p, []int{-1, 0}, []Label{{"test", name}})
		}
		m.Profile()
	})
}

func BenchmarkProfileMarshal(b *testing.B) {
	in := benchInput()
	benchBoth(b, func() { baseMarshal(in.p) }, func() { in.p.marshal() })
}

func BenchmarkProfileEncode(b *testing.B) {
	in := benchInput()
	benchBoth(b, func() { _ = baseEncode(in.p, io.Discard) }, func() { _ = in.p.Encode(io.Discard) })
}

func benchOutput() *Output {
	o := NewOutput()
	o.Mode = ModeLabeled
	for i := range 400 {
		top := make([]FuncStat, 10)
		for j := range top {
			top[j] = FuncStat{Name: fmt.Sprintf("example.com/module/pkg.(*T%d).Method%d", i, j), File: "/src/file.go", Flat: int64(1e9 / (j + 1)), Cum: int64(2e9 / (j + 1))}
		}
		o.Tests = append(o.Tests, &TestProfile{Package: "example.com/module/pkg", Name: fmt.Sprint("TestNumber", i), Passed: i%9 != 0, WallMS: []float64{1.25, 3.5, 2}, CPUNanos: 12345678, AllocBytes: 99999, TopCPU: top, TopAlloc: top})
	}
	return o
}

func BenchmarkReport(b *testing.B) {
	o := benchOutput()
	for name, fn := range map[string]func(io.Writer, *Output) error{"pretty": WritePretty, "ai": WriteAI, "json": WriteJSON} {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				_ = fn(io.Discard, o)
			}
		})
	}
}
