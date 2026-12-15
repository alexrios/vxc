package cache

import (
	"bytes"
	"crypto/sha256"
	"encoding/gob"
	"reflect"
	"testing"
	"time"
)

func sampleEntries() map[string]entry {
	return map[string]entry{
		"a.go":            {Size: 12, MTime: 1700000000123456789, Key: Key{1, 2, 3}, Dir: Key{9}, Stamped: 1700000005000000000},
		"pkg/b/b_test.go": {Size: 0, MTime: -5, CTime: 6, Key: Key{255}, Unformatted: true, Scope: Named, Lines: []int{3, 17, 42}},
		"":                {Size: 1 << 40},
		"ünï/c.go":        {Size: 7, MTime: 8, Dir: Key{4, 4, 4}, Stamped: -1},
	}
}

func TestCodecRoundTrip(t *testing.T) {
	want := sampleEntries()
	if got := decode(encode(want)); !reflect.DeepEqual(got, want) {
		t.Fatalf("round trip: got %v, want %v", got, want)
	}
	if got := decode(encode(map[string]entry{})); got == nil || len(got) != 0 {
		t.Fatalf("empty cache: got %v", got)
	}
}

func TestCodecRejectsDamagedFiles(t *testing.T) {
	data := encode(sampleEntries())
	for n := range data {
		if decode(data[:n]) != nil {
			t.Fatalf("a file cut at %d of %d bytes was accepted", n, len(data))
		}
	}
	for i := range data {
		bad := append([]byte(nil), data...)
		bad[i] ^= 0x40
		if decode(bad) != nil {
			t.Fatalf("a file with byte %d changed was accepted", i)
		}
	}
	if decode(nil) != nil || decode([]byte("garbage")) != nil {
		t.Fatal("garbage was accepted")
	}
}

func TestOpenAndSaveKeepEntries(t *testing.T) {
	dir := t.TempDir()
	c := Open(dir, "ns", time.Now)
	c.entries = sampleEntries()
	c.dirty = true
	if err := c.Save(nil); err != nil {
		t.Fatal(err)
	}
	if got := Open(dir, "ns", time.Now).entries; !reflect.DeepEqual(got, sampleEntries()) {
		t.Fatalf("reopened cache differs: %v", got)
	}
}

func benchEntries() map[string]entry {
	m := make(map[string]entry, 18000)
	for i := range 18000 {
		m["staging/src/k8s.io/api/core/v1/file"+string(rune('a'+i%26))+string(rune('a'+i/26%26))+string(rune('a'+i/676%26))+".go"] = entry{Size: int64(i), MTime: int64(i) * 1000003, Key: Key{byte(i)}, Dir: Key{byte(i >> 3)}, Stamped: int64(i) * 7}
	}
	return m
}

func BenchmarkGobDecode18k(b *testing.B) {
	var buf bytes.Buffer
	if err := gob.NewEncoder(&buf).Encode(benchEntries()); err != nil {
		b.Fatal(err)
	}
	data := buf.Bytes()
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		out := map[string]entry{}
		if err := gob.NewDecoder(bytes.NewReader(data)).Decode(&out); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkDecode18k(b *testing.B) {
	data := encode(benchEntries())
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if decode(data) == nil {
			b.Fatal("decode failed")
		}
	}
}

func BenchmarkGobEncode18k(b *testing.B) {
	m := benchEntries()
	b.ReportAllocs()
	for b.Loop() {
		var buf bytes.Buffer
		if err := gob.NewEncoder(&buf).Encode(m); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkEncode18k(b *testing.B) {
	m := benchEntries()
	b.ReportAllocs()
	for b.Loop() {
		_ = encode(m)
	}
}

func TestContentKeySeparatesInputs(t *testing.T) {
	c := Open(t.TempDir(), "ns", time.Now)
	d := Open(t.TempDir(), "other", time.Now)
	src := []byte("package a\n")
	seen := map[Key]string{}
	for name, k := range map[string]Key{
		"base": c.ContentKey("m", src), "again": c.ContentKey("m", src), "mod": c.ContentKey("n", src),
		"src": c.ContentKey("m", []byte("package b\n")), "ns": d.ContentKey("m", src), "empty": c.ContentKey("", nil),
	} {
		if prev, dup := seen[k]; dup && (prev != "base" || name != "again") && (prev != "again" || name != "base") {
			t.Fatalf("%s and %s share a key", prev, name)
		}
		seen[k] = name
	}
	first := c.ContentKey("m", src)
	if second := c.ContentKey("m", src); first != second {
		t.Fatal("the key is not stable")
	}
}

func BenchmarkContentKey11k(b *testing.B) {
	c := Open(b.TempDir(), "ns", time.Now)
	src := bytes.Repeat([]byte("package a // x\n"), 800)
	b.SetBytes(int64(len(src)))
	for b.Loop() {
		_ = c.ContentKey("mod", src)
	}
}

func BenchmarkSha256Key11k(b *testing.B) {
	src := bytes.Repeat([]byte("package a // x\n"), 800)
	ns := make([]byte, 32)
	b.SetBytes(int64(len(src)))
	for b.Loop() {
		h := sha256.New()
		_, _ = h.Write(ns)
		_, _ = h.Write([]byte("mod"))
		_, _ = h.Write([]byte{0})
		_, _ = h.Write(src)
		_ = h.Sum(nil)
	}
}
