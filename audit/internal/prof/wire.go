// Package prof profiles Go tests one by one: per-test pprof profiles, exact call probes, causal virtual speedups and a regression budget.
package prof

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math/bits"
)

var errTruncated = errors.New("profile: truncated protobuf")

const (
	wireVarint  = 0
	wireFixed64 = 1
	wireBytes   = 2
	wireFixed32 = 5
)

type fields struct {
	b    []byte
	num  int
	wire int
	v    uint64
	data []byte
}

func (f *fields) next() error {
	b := f.b
	tag, at := uvarint(b, 0)
	if at < 0 {
		return errTruncated
	}
	f.num, f.wire, f.v, f.data = int(tag>>3), int(tag&7), 0, nil
	switch f.wire {
	case wireVarint:
		if f.v, at = uvarint(b, at); at < 0 {
			return errTruncated
		}
	case wireBytes:
		var n uint64
		if n, at = uvarint(b, at); at < 0 || uint64(len(b)-at) < n {
			return errTruncated
		}
		f.data = b[at : at+int(n)]
		at += int(n)
	case wireFixed64:
		if len(b)-at < 8 {
			return errTruncated
		}
		f.v = binary.LittleEndian.Uint64(b[at:])
		at += 8
	case wireFixed32:
		if len(b)-at < 4 {
			return errTruncated
		}
		f.v = uint64(binary.LittleEndian.Uint32(b[at:]))
		at += 4
	default:
		return fmt.Errorf("profile: unsupported wire type %d", f.wire)
	}
	f.b = b[at:]
	return nil
}

func uvarint(b []byte, at int) (uint64, int) {
	if at < len(b) && b[at] < 0x80 {
		return uint64(b[at]), at + 1
	}
	v, n := binary.Uvarint(b[at:])
	if n <= 0 {
		return 0, -1
	}
	return v, at + n
}

const continuation = 0x8080808080808080

func countVarints(b []byte) int {
	n := 0
	for ; len(b) >= 8; b = b[8:] {
		n += bits.OnesCount64(^binary.LittleEndian.Uint64(b) & continuation)
	}
	for _, c := range b {
		if c < 0x80 {
			n++
		}
	}
	return n
}

func unpack[T int64 | uint64](dst []T, b []byte) error {
	at := 0
	for i := range dst {
		if at+1 < len(b) && b[at] >= 0x80 && b[at+1] < 0x80 {
			dst[i] = T(b[at]&0x7f) | T(b[at+1])<<7
			at += 2
			continue
		}
		var v uint64
		if v, at = uvarint(b, at); at < 0 {
			return errTruncated
		}
		dst[i] = T(v)
	}
	if at != len(b) {
		return errTruncated
	}
	return nil
}

const arenaChunk = 4096

type arena[T any] struct {
	free []T
	left int
}

func (a *arena[T]) take(n int) []T {
	if n > len(a.free) {
		a.free = make([]T, max(n, min(arenaChunk, a.left)))
	}
	s := a.free[:n:n]
	a.free = a.free[n:]
	return s
}

type encoder struct{ b []byte }

func (e *encoder) tag(num, wire int) { e.b = binary.AppendUvarint(e.b, uint64(num<<3|wire)) }

func (e *encoder) uint(num int, v uint64) {
	if v == 0 {
		return
	}
	e.tag(num, wireVarint)
	e.b = binary.AppendUvarint(e.b, v)
}

func (e *encoder) int(num int, v int64) { e.uint(num, uint64(v)) }

func (e *encoder) string(num int, s string) {
	e.tag(num, wireBytes)
	e.b = binary.AppendUvarint(e.b, uint64(len(s)))
	e.b = append(e.b, s...)
}

func (e *encoder) open(num int) int {
	e.tag(num, wireBytes)
	e.b = append(e.b, 0)
	return len(e.b)
}

func (e *encoder) close(start int) {
	n := len(e.b) - start
	if n < 0x80 {
		e.b[start-1] = byte(n)
		return
	}
	var size [binary.MaxVarintLen64]byte
	w := binary.PutUvarint(size[:], uint64(n))
	e.b = append(e.b, size[1:w]...)
	copy(e.b[start+w-1:], e.b[start:start+n])
	copy(e.b[start-1:], size[:w])
}

func packed[T int64 | uint64](e *encoder, num int, vs []T) {
	if len(vs) == 0 {
		return
	}
	start := e.open(num)
	b := e.b
	for _, v := range vs {
		b = binary.AppendUvarint(b, uint64(v))
	}
	e.b = b
	e.close(start)
}
