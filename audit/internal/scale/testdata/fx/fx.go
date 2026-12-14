package fx

import (
	"bufio"
	"io"
	"log"
	"maps"
	"net/http"
	"slices"
	"sort"
	"strings"
)

func HasDup(xs []int) bool {
	for i := range xs {
		for j := range xs {
			if i != j && xs[i] == xs[j] {
				return true
			}
		}
	}
	return false
}

func Intersect(a, b []int) []int {
	var out []int
	for _, x := range a {
		if slices.Contains(b, x) {
			out = append(out, x)
		}
	}
	return out
}

func Dedup(xs []string) []string {
	var seen []string
	for _, x := range xs {
		if !slices.Contains(seen, x) {
			seen = append(seen, x)
		}
	}
	return seen
}

func Join(parts []string) string {
	s := ""
	for _, p := range parts {
		s += p + ","
	}
	return s
}

func SortEach(xs []int) int {
	sum := 0
	for i := range xs {
		sort.Ints(xs)
		sum += xs[i]
	}
	return sum
}

func Snapshots(m map[string]int) int {
	t := 0
	for range m {
		c := maps.Clone(m)
		t += len(c)
	}
	return t
}

func Weights(words []string, sep string) int {
	n := 0
	for range words {
		parts := strings.Split(sep, ",")
		n += len(parts)
	}
	return n
}

func Window(xs []int) int {
	s := 0
	for i := range xs {
		for j := i; j < len(xs) && j < i+4; j++ {
			s += xs[j]
		}
	}
	return s
}

func Recent(xs []int) int {
	var seen []int
	c := 0
	for _, x := range xs {
		if slices.Contains(seen, x) {
			c++
		}
		seen = append(seen, x)
		if len(seen) > 8 {
			seen = seen[1:]
		}
	}
	return c
}

func Indexed(xs []int) int {
	m := map[int]bool{}
	for _, x := range xs {
		m[x] = true
	}
	c := 0
	for _, x := range xs {
		if m[x] {
			c++
		}
	}
	return c
}

func Total(rows [][]int) int {
	t := 0
	for _, r := range rows {
		for _, v := range r {
			t += v
		}
	}
	return t
}

func Label(xs []string) string {
	s := ""
	for i := 0; i < len(xs) && i < 8; i++ {
		s += xs[i]
	}
	return s
}

func FirstOnly(xs []int, sep string) int {
	var parts []string
	for i := range xs {
		if i == 0 {
			parts = strings.Split(sep, ",")
		}
	}
	return len(parts)
}

func Eager(xs []int) int {
	s := 0
	for _, x := range xs {
		for _, y := range xs {
			if x >= 0 {
				s += y
				break
			}
		}
	}
	return s
}

func Cross(a, b []int) int {
	s := 0
	for _, x := range a {
		for _, y := range b {
			s += x * y
		}
	}
	return s
}

func SumPairs(xs []int) int {
	s := 0
	for _, x := range xs {
		for _, y := range xs {
			s += x * y
		}
	}
	return s
}

type Logger interface{ Note(string) }

type quiet struct{}

func (quiet) Note(string) {}

type Store struct {
	log   Logger
	names []string
}

func NewStore() *Store { return &Store{log: quiet{}} }

func (s *Store) AddAll(xs []string) {
	for _, x := range xs {
		s.log.Note(x)
		if !slices.Contains(s.names, x) {
			s.names = append(s.names, x)
		}
	}
}

type Registry struct{ names []string }

func NewRegistry() *Registry { return &Registry{} }

func (r *Registry) Add(name string) {
	if !slices.Contains(r.names, name) {
		r.names = append(r.names, name)
	}
}

type Index struct{ seen map[string]bool }

func NewIndex() *Index { return &Index{seen: map[string]bool{}} }

func (x *Index) Add(name string) {
	x.seen[name] = true
}

func DropEvens(xs []int) []int {
	for i := 0; i < len(xs); {
		if xs[i]%2 == 0 {
			xs = append(xs[:i], xs[i+1:]...)
		} else {
			i++
		}
	}
	return xs
}

func Lines(r io.Reader) string {
	sc := bufio.NewScanner(r)
	out := ""
	for sc.Scan() {
		out += sc.Text() + ";"
	}
	return out
}

type Pair struct{ left, right []int }

func NewPair() *Pair { return &Pair{left: []int{1, 2, 3}, right: []int{4, 5, 6}} }

func (p *Pair) Cross() int {
	s := 0
	for _, x := range p.left {
		for _, y := range p.right {
			s += x * y
		}
	}
	return s
}

func Canon(keys []string) []string {
	var out []string
	for _, k := range keys {
		if !slices.Contains(out, http.CanonicalHeaderKey(k)) {
			out = append(out, http.CanonicalHeaderKey(k))
		}
	}
	return out
}

func Fetch(urls []string) int {
	n := 0
	for _, u := range urls {
		if _, err := http.Get(u); err == nil {
			n++
		}
	}
	return n
}

func Logged(xs []string) int {
	n := 0
	for _, x := range xs {
		log.Printf("%s", x)
		n++
	}
	return n
}

func Dies(xs []string) int {
	for range xs {
		log.Fatal("stop")
	}
	return 0
}

func Body(s string) int {
	lines := strings.Split(s, "\n")
	if len(lines) < 3 || lines[0] != "<<" || lines[len(lines)-1] != ">>" {
		return 0
	}
	c := 0
	for i := 1; i < len(lines)-1; i++ {
		for j := 1; j < len(lines)-1; j++ {
			if lines[i] == lines[j] {
				c++
			}
		}
	}
	return c
}

type Queue struct{ items []int }

func (q *Queue) Push(v int) { q.items = append(q.items, v) }

func (q *Queue) Shift() int {
	if len(q.items) == 0 {
		return 0
	}
	v := q.items[0]
	for pass := 0; pass < 32; pass++ {
		for i := 1; i < len(q.items); i++ {
			q.items[i-1] = q.items[i]
		}
	}
	q.items = q.items[:len(q.items)-1]
	return v
}

type Ring struct {
	items []int
	head  int
}

func (r *Ring) Push(v int) { r.items = append(r.items, v) }

func (r *Ring) Shift() int {
	if r.head >= len(r.items) {
		return 0
	}
	v := r.items[r.head]
	r.head++
	return v
}
