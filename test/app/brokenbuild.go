package app

import (
	"io"
	"strings"
	"sync"

	"github.com/versatile-sh/vxc/kit/load"
)

type brokenBuild struct {
	compile map[string]string
	tests   map[string]bool
	blocks  map[string]*buildBlock
	shown   map[string]bool
	mu      *sync.Mutex
}

type buildBlock struct {
	raw    string
	label  string
	vetted bool
	lines  []string
	extra  []*buildBlock
}

func parseBrokenBuild(stderr string) brokenBuild {
	b := brokenBuild{compile: map[string]string{}, tests: map[string]bool{}, blocks: map[string]*buildBlock{}, shown: map[string]bool{}, mu: &sync.Mutex{}}
	var cur *buildBlock
	var key string
	for line := range strings.Lines(stderr) {
		if !strings.HasSuffix(line, "\n") {
			line += "\n"
		}
		head, ok := strings.CutPrefix(line, "# ")
		if !ok {
			if cur != nil {
				cur.raw += line
				cur.lines = append(cur.lines, line)
			}
			continue
		}
		fields := strings.Fields(head)
		if cur != nil && len(fields) == 1 && strings.HasPrefix(fields[0], "[") && len(cur.lines) == 0 && !cur.vetted {
			cur.raw += line
			cur.vetted = true
			if base := strings.TrimSuffix(key, "_test"); base != key {
				delete(b.compile, key)
				b.tests[base] = true
				if b.blocks[key] == cur {
					delete(b.blocks, key)
				}
				key = base
				b.attach(key, cur)
			}
			cur.label = key + " [" + key + ".test]"
			continue
		}
		switch len(fields) {
		case 1:
			b.compile[fields[0]] = ""
			key = fields[0]
			cur = &buildBlock{raw: line, label: key}
		case 2:
			b.tests[strings.TrimSuffix(fields[0], "_test")] = true
			key = strings.TrimSuffix(fields[0], "_test")
			cur = &buildBlock{raw: line, label: strings.TrimSpace(head)}
		default:
			cur = nil
			continue
		}
		b.attach(key, cur)
	}
	return b
}

func (b brokenBuild) attach(key string, blk *buildBlock) {
	if prev := b.blocks[key]; prev != nil && prev != blk {
		prev.extra = append(prev.extra, blk)
		return
	}
	b.blocks[key] = blk
}

func (b brokenBuild) breaks(p *load.Package) bool {
	if b.tests[p.ImportPath] {
		return true
	}
	return len(b.compile) > 0 && brokenDependency(p, b.compile) != nil
}

func (b brokenBuild) outcome(p *load.Package, asJSON bool, stderr io.Writer) (outcome, bool) {
	owner := p.ImportPath
	blk := b.blocks[owner]
	if blk == nil || !blk.vetted && !b.tests[owner] {
		return outcome{}, false
	}
	b.mu.Lock()
	first := !b.shown[owner]
	b.shown[owner] = true
	b.mu.Unlock()
	chunks := []string(nil)
	if first {
		chunks = blk.allChunks()
		if !asJSON {
			_, _ = io.WriteString(stderr, blk.allRaw())
		}
	}
	r := failedChunks(p.ImportPath, blk.label, chunks, "build failed")
	if !asJSON {
		r.output = nil
	}
	return r, true
}

func (k *buildBlock) allRaw() string {
	raw := k.raw
	for _, e := range k.extra {
		raw += e.raw
	}
	return raw
}

func (k *buildBlock) allChunks() []string {
	chunks := k.chunks()
	for _, e := range k.extra {
		chunks = append(chunks, e.chunks()...)
	}
	return chunks
}

func (k *buildBlock) chunks() []string {
	if !k.vetted {
		head, _, _ := strings.Cut(k.raw, "\n")
		return []string{head + "\n", strings.Join(k.lines, "")}
	}
	head, rest, _ := strings.Cut(k.raw, "\n")
	second, _, _ := strings.Cut(rest, "\n")
	return append([]string{head + "\n", second + "\n"}, k.lines...)
}
