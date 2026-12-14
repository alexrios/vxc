package dupl

import (
	"crypto/sha1"
	"sort"
)

const maxChildrenSerial = 10_000

type node struct {
	Typ      int
	Filename string
	Pos, End int
	Children []*node
	Owns     int
}

type syntaxMatch struct {
	hash  string
	frags [][]*node
}

func serialize(n *node) []*node {
	stream := make([]*node, 0, 10)
	serial(n, &stream)
	return stream
}

func serial(n *node, stream *[]*node) int {
	*stream = append(*stream, n)
	var count int
	for i, child := range n.Children {
		if i > maxChildrenSerial {
			break
		}
		count += serial(child, stream)
	}
	n.Owns = count
	return count + 1
}

func findSyntaxUnits(data []*node, m match, threshold int) syntaxMatch {
	if len(m.ps) == 0 {
		return syntaxMatch{}
	}
	firstSeq := data[m.ps[0] : m.ps[0]+m.len]
	indexes := unitsIndexes(firstSeq, threshold)

	indexCnt := len(indexes)
	if indexCnt > 0 {
		lasti := indexes[indexCnt-1]
		firstn := firstSeq[lasti]
		for i := 1; i < len(m.ps); i++ {
			n := data[int(m.ps[i])+lasti]
			if firstn.Owns != n.Owns {
				indexes = indexes[:indexCnt-1]
				break
			}
		}
	}
	if len(indexes) == 0 || isCyclic(indexes, firstSeq) || spansMultipleFiles(indexes, firstSeq) {
		return syntaxMatch{}
	}

	frags := make([][]*node, len(m.ps))
	for i, p := range m.ps {
		frags[i] = make([]*node, len(indexes))
		for j, index := range indexes {
			frags[i][j] = data[int(p)+index]
		}
	}

	lastIndex := indexes[len(indexes)-1]
	return syntaxMatch{hash: hashSeq(firstSeq[indexes[0] : lastIndex+firstSeq[lastIndex].Owns]), frags: frags}
}

func unitsIndexes(nodeSeq []*node, threshold int) []int {
	var indexes []int
	var split bool
	for i := 0; i < len(nodeSeq); {
		n := nodeSeq[i]
		switch {
		case n.Owns >= len(nodeSeq)-i:
			i++
			split = true
			continue
		case n.Owns+1 < threshold:
			split = true
		default:
			if split {
				indexes = indexes[:0]
				split = false
			}
			indexes = append(indexes, i)
		}
		i += n.Owns + 1
	}
	return indexes
}

func isCyclic(indexes []int, nodes []*node) bool {
	cnt := len(indexes)
	if cnt <= 1 {
		return false
	}

	alts := make(map[int]bool)
	for i := 1; i <= cnt/2; i++ {
		if cnt%i == 0 {
			alts[i] = true
		}
	}

	for i := 0; i < indexes[cnt/2]; i++ {
		nstart := nodes[i+indexes[0]]
		for _, alt := range sortedKeys(alts) {
			switch altOutcome(i, alt, indexes, nodes, nstart) {
			case altReturn:
				return true
			case altDelete:
				delete(alts, alt)
			}
		}
		if len(alts) == 0 {
			return false
		}
	}
	return true
}

type altVerdict int

const (
	altKeep altVerdict = iota
	altDelete
	altReturn
)

func altOutcome(i, alt int, indexes []int, nodes []*node, nstart *node) altVerdict {
	for j := alt; j < len(indexes); j += alt {
		index := i + indexes[j]
		if index < len(nodes) {
			nalt := nodes[index]
			if nstart.Owns == nalt.Owns && nstart.Typ == nalt.Typ {
				continue
			}
		} else if i >= indexes[alt] {
			return altReturn
		}
		return altDelete
	}
	return altKeep
}

func sortedKeys(m map[int]bool) []int {
	keys := make([]int, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	return keys
}

func spansMultipleFiles(indexes []int, nodes []*node) bool {
	if len(indexes) < 2 {
		return false
	}
	f := nodes[indexes[0]].Filename
	for i := 1; i < len(indexes); i++ {
		if nodes[indexes[i]].Filename != f {
			return true
		}
	}
	return false
}

func hashSeq(nodes []*node) string {
	h := sha1.New()
	bytes := make([]byte, len(nodes))
	for i, n := range nodes {
		bytes[i] = byte(n.Typ)
	}
	h.Write(bytes)
	return string(h.Sum(nil))
}
