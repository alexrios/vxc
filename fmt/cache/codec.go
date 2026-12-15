package cache

import (
	"bytes"
	"encoding/binary"
	"math"

	"github.com/zeebo/xxh3"
)

var magic = []byte("vxfmt-cache-6\n")

const sumLen = 8

func encode(m map[string]entry) []byte {
	b := binary.AppendUvarint(bytes.Clone(magic), uint64(len(m)))
	for path, e := range m {
		b = binary.AppendUvarint(b, uint64(len(path)))
		b = append(b, path...)
		b = binary.AppendVarint(b, e.Size)
		b = binary.AppendVarint(b, e.MTime)
		b = binary.AppendVarint(b, e.CTime)
		b = append(b, e.Key[:]...)
		b = append(b, e.Dir[:]...)
		var flags byte
		if e.Unformatted {
			flags = 1
		}
		flags |= byte(e.Scope) << 1
		if len(e.Lines) > 0 {
			flags |= 1 << 3
		}
		b = append(b, flags)
		b = binary.AppendVarint(b, e.Stamped)
		if len(e.Lines) > 0 {
			b = binary.AppendUvarint(b, uint64(len(e.Lines)))
			for _, line := range e.Lines {
				b = binary.AppendVarint(b, int64(line))
			}
		}
	}
	return binary.LittleEndian.AppendUint64(b, xxh3.Hash(b))
}

func decode(data []byte) map[string]entry {
	if len(data) < len(magic)+sumLen || !bytes.HasPrefix(data, magic) {
		return nil
	}
	body := data[:len(data)-sumLen]
	if binary.LittleEndian.Uint64(data[len(body):]) != xxh3.Hash(body) {
		return nil
	}
	text := string(body)
	d := decoder{b: body[len(magic):], text: text[len(magic):]}
	n := d.uvarint()
	m := make(map[string]entry, min(n, uint64(len(d.b))))
	for range n {
		path := d.str()
		var e entry
		e.Size, e.MTime, e.CTime = d.varint(), d.varint(), d.varint()
		copy(e.Key[:], d.take(len(e.Key)))
		copy(e.Dir[:], d.take(len(e.Dir)))
		flags := d.take(1)[0]
		e.Unformatted, e.Scope = flags&1 != 0, Scope(flags>>1&3)
		e.Stamped = d.varint()
		if flags&(1<<3) != 0 {
			count := d.uvarint()
			if d.bad || count == 0 || count > uint64(len(d.b)) || count > math.MaxInt32 {
				return nil
			}
			e.Lines = make([]int, count)
			for i := range e.Lines {
				v := d.varint()
				if d.bad || v <= 0 || v > math.MaxInt32 {
					return nil
				}
				e.Lines[i] = int(v)
			}
		}
		if d.bad {
			return nil
		}
		m[path] = e
	}
	if d.bad || len(d.b) != 0 {
		return nil
	}
	return m
}

type decoder struct {
	b    []byte
	text string
	bad  bool
}

func (d *decoder) uvarint() uint64 {
	v, n := binary.Uvarint(d.b)
	if n <= 0 {
		d.bad = true
		return 0
	}
	d.skip(n)
	return v
}

func (d *decoder) varint() int64 {
	v, n := binary.Varint(d.b)
	if n <= 0 {
		d.bad = true
		return 0
	}
	d.skip(n)
	return v
}

func (d *decoder) skip(n int) {
	d.b = d.b[n:]
	d.text = d.text[n:]
}

func (d *decoder) take(n int) []byte {
	if d.bad || n > len(d.b) {
		d.bad = true
		return make([]byte, max(n, 1))
	}
	out := d.b[:n]
	d.skip(n)
	return out
}

func (d *decoder) str() string {
	n := d.uvarint()
	if d.bad || n > uint64(len(d.b)) || n > math.MaxInt32 {
		d.bad = true
		return ""
	}
	s := d.text[:n]
	d.skip(int(n))
	return s
}
