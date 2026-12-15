package fixapply

import (
	"cmp"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/versatile-sh/vxc/kit/port"
)

// Edit describes the replacement of the byte range [Start, End) with New.
type Edit struct {
	Start int
	End   int
	New   string
}

// SortEdits orders edits stably by (Start, End) offset so insertions precede deletions at the same point.
func SortEdits(edits []Edit) {
	sort.Stable(editsSort(edits))
}

type editsSort []Edit

func (a editsSort) Len() int { return len(a) }
func (a editsSort) Less(i, j int) bool {
	if d := a[i].Start - a[j].Start; d != 0 {
		return d < 0
	}
	return a[i].End < a[j].End
}
func (a editsSort) Swap(i, j int) { a[i], a[j] = a[j], a[i] }

// Merge merges two valid, ordered edit lists, coalescing identical edits and returning false on conflict.
func Merge(x, y []Edit) ([]Edit, bool) {
	x = slices.Clone(x)
	y = slices.Clone(y)

	var merged []Edit
	add := func(edit Edit) {
		merged = append(merged, edit)
	}
	var xi, yi int
	for xi < len(x) && yi < len(y) {
		px := &x[xi]
		py := &y[yi]

		if *px == *py {
			add(*px)
			xi++
			yi++
		} else if px.End <= py.Start {
			add(*px)
			xi++
		} else if py.End <= px.Start {
			add(*py)
			yi++
		} else if px.Start < py.Start {
			add(Edit{Start: px.Start, End: py.Start})
			px.Start = py.Start
		} else if py.Start < px.Start {
			add(Edit{Start: py.Start, End: px.Start})
			py.Start = px.Start
		} else {
			return nil, false
		}
	}
	for ; xi < len(x); xi++ {
		add(x[xi])
	}
	for ; yi < len(y); yi++ {
		add(y[yi])
	}
	return merged, true
}

// ApplyBytes applies edits to src and returns a new byte slice, failing on out-of-bounds or overlapping edits.
func ApplyBytes(src []byte, edits []Edit) ([]byte, error) {
	edits, size, err := validateEdits(len(src), edits)
	if err != nil {
		return nil, err
	}
	out := make([]byte, 0, size)
	lastEnd := 0
	for _, edit := range edits {
		if lastEnd < edit.Start {
			out = append(out, src[lastEnd:edit.Start]...)
		}
		out = append(out, edit.New...)
		lastEnd = edit.End
	}
	out = append(out, src[lastEnd:]...)
	if len(out) != size {
		return nil, fmt.Errorf("apply size mismatch: got %d, want %d", len(out), size)
	}
	return out, nil
}

func validateEdits(srcLen int, edits []Edit) ([]Edit, int, error) {
	if !sort.IsSorted(editsSort(edits)) {
		edits = slices.Clone(edits)
		SortEdits(edits)
	}
	size := srcLen
	lastEnd := 0
	for _, edit := range edits {
		if edit.Start < 0 || edit.Start > edit.End || edit.End > srcLen {
			return nil, 0, fmt.Errorf("diff has out-of-bounds edits")
		}
		if edit.Start < lastEnd {
			return nil, 0, fmt.Errorf("diff has overlapping edits")
		}
		size += len(edit.New) + edit.Start - edit.End
		lastEnd = edit.End
	}
	return edits, size, nil
}

// DedupeFixes removes duplicate fixes that carry identical sorted TextEdits, preserving first occurrence order.
func DedupeFixes(fixes []port.SuggestedFix) []port.SuggestedFix {
	if len(fixes) <= 1 {
		return fixes
	}
	seen := make(map[string]struct{}, len(fixes))
	out := make([]port.SuggestedFix, 0, len(fixes))
	for _, fix := range fixes {
		key := fixKey(fix.Edits)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, fix)
	}
	return out
}

func fixKey(edits []port.TextEdit) string {
	sorted := slices.Clone(edits)
	slices.SortStableFunc(sorted, func(a, b port.TextEdit) int {
		if c := cmp.Compare(a.File, b.File); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Start, b.Start); c != 0 {
			return c
		}
		return cmp.Compare(a.End, b.End)
	})
	var b strings.Builder
	for _, e := range sorted {
		b.WriteString(strconv.Itoa(len(e.File)))
		b.WriteByte(':')
		b.WriteString(e.File)
		b.WriteByte(':')
		b.WriteString(strconv.Itoa(e.Start))
		b.WriteByte(':')
		b.WriteString(strconv.Itoa(e.End))
		b.WriteByte(':')
		b.WriteString(strconv.Itoa(len(e.NewText)))
		b.WriteByte(':')
		b.Write(e.NewText)
		b.WriteByte('\n')
	}
	return b.String()
}
