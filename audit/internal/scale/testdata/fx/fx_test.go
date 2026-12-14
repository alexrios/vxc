package fx

import (
	"strings"
	"testing"
)

func TestAll(t *testing.T) {
	xs := []int{1, 2, 3}
	ss := []string{"a", "b"}
	HasDup(xs)
	Intersect(xs, xs)
	Dedup(ss)
	Join(ss)
	SortEach(xs)
	Snapshots(map[string]int{"a": 1})
	Weights(ss, "a,b")
	Window(xs)
	Recent(xs)
	Indexed(xs)
	Total([][]int{xs})
	Label(ss)
	FirstOnly(xs, "a,b")
	Eager(xs)
	Cross(xs, xs)
	NewStore().AddAll(ss)
	SumPairs(xs)
	NewRegistry().Add("a")
	NewIndex().Add("a")
	DropEvens([]int{1, 2, 3, 4})
	NewPair().Cross()
	Body("<<\nx\n>>")
	q := &Queue{}
	q.Push(1)
	q.Shift()
	r := &Ring{}
	r.Push(1)
	r.Shift()
	Canon(ss)
	Fetch(nil)
	Logged(nil)
	Dies(nil)
	Lines(strings.NewReader("a\nb\nc\n"))
}
