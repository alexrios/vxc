package typed

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"slices"
	"sync"

	"github.com/versatile-sh/vxc/kit/cache"
)

const (
	defaultEncoderCap   = 4096
	maxPooledEncoderCap = 256 << 10
)

var encoderPool = sync.Pool{
	New: func() any {
		return &encoder{b: make([]byte, 0, defaultEncoderCap)}
	},
}

func acquireEncoder() *encoder {
	e := encoderPool.Get().(*encoder)
	e.reset()
	return e
}

func releaseEncoder(e *encoder) {
	if cap(e.b) <= maxPooledEncoderCap {
		e.reset()
		encoderPool.Put(e)
	}
}

type encoder struct {
	b   []byte
	bad bool
}

func (e *encoder) reset() {
	e.b = e.b[:0]
	e.bad = false
}

var errOutOfRange = errors.New("a value does not fit the cache entry format")

func (e *encoder) num(v int) *encoder {
	if v < 0 || v > math.MaxInt32 {
		e.bad = true
		return e
	}
	e.b = binary.AppendUvarint(e.b, uint64(v))
	return e
}

func (e *encoder) str(s string) *encoder {
	e.num(len(s))
	e.b = append(e.b, s...)
	return e
}

func (e *encoder) bytes() ([]byte, error) {
	if e.bad {
		return nil, errOutOfRange
	}
	return e.b, nil
}

type decoder struct {
	b   []byte
	bad bool
}

func (d *decoder) num() int {
	v, n := binary.Uvarint(d.b)
	if n <= 0 || v > math.MaxInt32 {
		d.bad = true
		return 0
	}
	d.b = d.b[n:]
	return int(v)
}

func (d *decoder) bytes(n int) []byte {
	if d.bad || n < 0 || n > len(d.b) {
		d.bad = true
		return nil
	}
	out := d.b[:n:n]
	d.b = d.b[n:]
	return out
}

func (d *decoder) str() string { return string(d.bytes(d.num())) }

func (d *decoder) key() cache.Key {
	var k cache.Key
	copy(k[:], d.bytes(len(k)))
	return k
}

const (
	flagDepErrors = 1 << iota
	flagFacts
	flagFixesSaved
	flagHasFixes
	flagInlineExport
)

func (e entry) encode() ([]byte, error) {
	b := acquireEncoder()
	defer releaseEncoder(b)
	raw, err := e.encodeTo(b)
	if err != nil {
		return nil, err
	}
	return bytes.Clone(raw), nil
}

func (e entry) encodeTo(b *encoder) ([]byte, error) {
	flags := 0
	if e.DepErrors {
		flags |= flagDepErrors
	}
	if e.Facts {
		flags |= flagFacts
	}
	if e.FixesSaved {
		flags |= flagFixesSaved
	}
	if e.HasFixes {
		flags |= flagHasFixes
	}
	if len(e.Export) > 0 {
		flags |= flagInlineExport
	}
	b.b = slices.Grow(b.b, len(e.Out)+16+len(e.Export))
	b.b = append(b.b, e.Out[:]...)
	b.num(flags).num(len(e.Findings))
	for _, f := range e.Findings {
		b.str(f.File).num(f.Line).num(f.Col).num(f.Offset).str(f.Rule).str(f.Message).str(f.Pkg).str(f.MainFile).num(f.MainLine).num(f.MainCol).num(f.Nth).num(f.Seq).num(f.From).num(f.To)
	}
	if len(e.Export) > 0 {
		b.num(len(e.Export))
		b.b = append(b.b, e.Export...)
	}
	return b.bytes()
}

func decodeEntry(raw []byte) (entry, bool) {
	d := &decoder{b: raw}
	e := entry{Out: d.key()}
	flags := d.num()
	e.DepErrors = flags&flagDepErrors != 0
	e.Facts = flags&flagFacts != 0
	e.FixesSaved = flags&flagFixesSaved != 0
	e.HasFixes = flags&flagHasFixes != 0
	n := d.num()
	if d.bad || n < 0 || n > len(d.b) {
		return entry{}, false
	}
	e.Findings = make([]finding, n)
	for i := range e.Findings {
		f := &e.Findings[i]
		f.File, f.Line, f.Col, f.Offset = d.str(), d.num(), d.num(), d.num()
		f.Rule, f.Message, f.Pkg = d.str(), d.str(), d.str()
		f.MainFile, f.MainLine, f.MainCol, f.Nth, f.Seq = d.str(), d.num(), d.num(), d.num(), d.num()
		f.From, f.To = d.num(), d.num()
	}
	if flags&flagInlineExport != 0 {
		e.Export = d.bytes(d.num())
	}
	return e, !d.bad && len(d.b) == 0
}

func (s factSet) encode() ([]byte, error) {
	b := acquireEncoder()
	defer releaseEncoder(b)
	raw, err := s.encodeTo(b)
	if err != nil {
		return nil, err
	}
	return bytes.Clone(raw), nil
}

func (s factSet) encodeTo(b *encoder) ([]byte, error) {
	b.b = slices.Grow(b.b, len(s.Stream)+len(s.Heads)*32+16)
	b.num(len(s.Heads))
	for _, h := range s.Heads {
		b.str(h.Analyzer).str(h.Obj).str(h.Type)
	}
	b.b = append(b.b, s.Stream...)
	return b.bytes()
}

func decodeFactSet(raw []byte) (factSet, bool) {
	d := &decoder{b: raw}
	n := d.num()
	if d.bad || n < 0 || n > len(d.b) {
		return factSet{}, false
	}
	s := factSet{Heads: make([]factHead, n)}
	for i := range s.Heads {
		s.Heads[i] = factHead{Analyzer: d.str(), Obj: d.str(), Type: d.str()}
	}
	s.Stream = d.b
	return s, !d.bad
}
