package fixapply_test

import (
	"bytes"
	"testing"

	"github.com/versatile-sh/vxc/lint/internal/fixapply"
)

func FuzzMergeApply(f *testing.F) {
	f.Add([]byte("package p\nvar a = 1\nvar b = 2\n"), uint16(10), uint16(15), "x = 3", uint16(20), uint16(25), "y = 4")
	f.Add([]byte("abcdef"), uint16(1), uint16(3), "XY", uint16(1), uint16(3), "XY")
	f.Add([]byte("abcdef"), uint16(2), uint16(2), "A", uint16(2), uint16(2), "B")
	f.Add([]byte("abcdef"), uint16(1), uint16(4), "X", uint16(2), uint16(5), "Y")

	f.Fuzz(func(t *testing.T, src []byte, s1, e1 uint16, r1 string, s2, e2 uint16, r2 string) {
		n := len(src)
		clamp := func(v uint16) int {
			if n == 0 {
				return 0
			}
			return int(v) % (n + 1)
		}
		a1, b1 := clamp(s1), clamp(e1)
		if a1 > b1 {
			a1, b1 = b1, a1
		}
		a2, b2 := clamp(s2), clamp(e2)
		if a2 > b2 {
			a2, b2 = b2, a2
		}

		x := []fixapply.Edit{{Start: a1, End: b1, New: r1}}
		y := []fixapply.Edit{{Start: a2, End: b2, New: r2}}

		outX, err := fixapply.ApplyBytes(src, x)
		if err != nil {
			t.Fatalf("ApplyBytes(x) failed: %v", err)
		}
		outY, err := fixapply.ApplyBytes(src, y)
		if err != nil {
			t.Fatalf("ApplyBytes(y) failed: %v", err)
		}

		merged, ok := fixapply.Merge(x, y)
		if !ok {
			return
		}
		outM, err := fixapply.ApplyBytes(src, merged)
		if err != nil {
			t.Fatalf("ApplyBytes(Merge(x,y)) failed: %v (x=%+v y=%+v merged=%+v)", err, x, y, merged)
		}

		if x[0] == y[0] && !bytes.Equal(outM, outX) {
			t.Fatalf("identical edits must coalesce to same output: got %q, want %q", outM, outX)
		}
		if b1 <= a2 && x[0] != y[0] {
			want := make([]byte, 0, len(src)+len(r1)+len(r2))
			want = append(want, src[:a1]...)
			want = append(want, r1...)
			want = append(want, src[b1:a2]...)
			want = append(want, r2...)
			want = append(want, src[b2:]...)
			if !bytes.Equal(outM, want) {
				t.Fatalf("disjoint merge mismatch: got %q, want %q", outM, want)
			}
		}
		_ = outY
	})
}
