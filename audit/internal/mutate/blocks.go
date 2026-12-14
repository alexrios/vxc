package mutate

import "sync"

type blockKey struct {
	File                string
	StartLine, StartCol int
	EndLine, EndCol     int
}

type blockIndex struct {
	mu  sync.Mutex
	ids map[blockKey]int
}

func (x *blockIndex) intern(keys []blockKey) []int {
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.ids == nil {
		x.ids = map[blockKey]int{}
	}
	out := make([]int, 0, len(keys))
	for _, k := range keys {
		id, ok := x.ids[k]
		if !ok {
			id = len(x.ids)
			x.ids[k] = id
		}
		out = append(out, id)
	}
	return out
}
