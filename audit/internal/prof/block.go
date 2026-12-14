package prof

import (
	"fmt"
	"path/filepath"
	"strings"
)

var blockExtra = labeledExtra{
	Name:    "block",
	Enabled: func(o Options) bool { return o.Block || o.Mutex },
	Helper:  func(pkgName string) []byte { return []byte("package " + pkgName + "\n") },
	Args:    blockArgs,
	Collect: collectBlock,
}

const idleName = "(background idle)"

const runtimeName = "(runtime)"

var idleLeaves = map[string]bool{
	"runtime.selectgo": true, "runtime.chanrecv": true, "runtime.chanrecv1": true, "runtime.chanrecv2": true,
	"runtime.chansend": true, "runtime.chansend1": true, "runtime.semacquire": true, "sync.runtime_Semacquire": true,
	"sync.(*Mutex).Lock": true, "sync.(*RWMutex).Lock": true, "sync.(*RWMutex).RLock": true,
	"sync.(*Cond).Wait": true, "sync.(*WaitGroup).Wait": true,
}

type delayTarget struct {
	file string
	set  func(t *TestProfile, ns int64, top []FuncStat)
}

func blockArgs(o Options, dir string, run int) []string {
	if run != 0 {
		return nil
	}
	var args []string
	if o.Block {
		args = append(args, "-test.blockprofile="+filepath.Join(dir, "all.block"))
	}
	if o.Mutex {
		args = append(args, "-test.mutexprofile="+filepath.Join(dir, "all.mutex"))
	}
	return args
}

func collectBlock(c *labeledCollect) error {
	if c.Run != 0 {
		return nil
	}
	var targets []delayTarget
	if c.Options.Block {
		targets = append(targets, delayTarget{"all.block", setBlock})
	}
	if c.Options.Mutex {
		targets = append(targets, delayTarget{"all.mutex", setMutex})
	}
	for _, d := range targets {
		p, err := readProfile(filepath.Join(c.Dir, d.file))
		if err != nil {
			return err
		}
		owned, rest, idle, rt := splitBlock(p, c.Tests)
		for name, q := range owned {
			if tp := c.Tests[name]; tp != nil {
				ns, top := summarizeDelay(q, c.Options.TopN)
				d.set(tp, ns, top)
			}
		}
		if shared := c.Tests[sharedName]; shared != nil {
			ns, top := summarizeDelay(rest, c.Options.TopN)
			d.set(shared, ns, top)
		}
		if bg := c.Tests[idleName]; bg != nil {
			ns, top := summarizeDelay(idle, c.Options.TopN)
			d.set(bg, ns, top)
		}
		if r := c.Tests[runtimeName]; r != nil {
			ns, top := summarizeDelay(rt, c.Options.TopN)
			d.set(r, ns, top)
		}
	}
	return nil
}

func setBlock(t *TestProfile, ns int64, top []FuncStat) {
	t.BlockNanos, t.TopBlock = ns, top
}

func setMutex(t *TestProfile, ns int64, top []FuncStat) {
	t.MutexNanos, t.TopMutex = ns, top
}

func summarizeDelay(p *Profile, topN int) (int64, []FuncStat) {
	col := p.TypeIndex("delay")
	if col < 0 {
		return 0, nil
	}
	return p.Total(col), headOf(p.Top(col), topN)
}

func splitBlock(p *Profile, tests map[string]*TestProfile) (owned map[string]*Profile, shared, idle, runtimeOwned *Profile) {
	byTest := map[string][]Sample{}
	var rest, bg, rt []Sample
	for _, s := range p.Samples {
		switch name := blockOwner(p, s, tests); {
		case name != "":
			byTest[name] = append(byTest[name], s)
		case isBackgroundIdle(p, s):
			bg = append(bg, s)
		case isRuntimeInternal(p, s):
			rt = append(rt, s)
		default:
			rest = append(rest, s)
		}
	}
	owned = make(map[string]*Profile, len(byTest))
	for name, ss := range byTest {
		owned[name] = withSamples(p, ss)
	}
	return owned, withSamples(p, rest), withSamples(p, bg), withSamples(p, rt)
}

func isRuntimeInternal(p *Profile, s Sample) bool {
	if len(s.LocationIDs) == 0 {
		return false
	}
	for _, id := range s.LocationIDs {
		loc := locationByID(p, id)
		if loc == nil {
			return false
		}
		for _, l := range loc.Lines {
			name := functionName(p, l.FuncID)
			if !strings.HasPrefix(name, "runtime.") && !strings.HasPrefix(name, "internal/runtime") {
				return false
			}
		}
	}
	return true
}

func isBackgroundIdle(p *Profile, s Sample) bool {
	if len(s.LocationIDs) == 0 {
		return false
	}
	loc := locationByID(p, s.LocationIDs[0])
	return loc != nil && len(loc.Lines) > 0 && idleLeaves[functionName(p, loc.Lines[0].FuncID)]
}

func withSamples(p *Profile, ss []Sample) *Profile {
	q := *p
	q.Samples = ss
	return &q
}

func blockOwner(p *Profile, s Sample, tests map[string]*TestProfile) string {
	for _, l := range s.Labels {
		if l.Key == labelKey {
			return l.Str
		}
	}
	for i := len(s.LocationIDs) - 1; i >= 0; i-- {
		loc := locationByID(p, s.LocationIDs[i])
		if loc == nil {
			continue
		}
		for j := len(loc.Lines) - 1; j >= 0; j-- {
			head, ok := testFrame(functionName(p, loc.Lines[j].FuncID))
			head = strings.TrimPrefix(head, ownerPrefix)
			if _, known := tests[head]; ok && known {
				return head
			}
		}
	}
	return ""
}

func frameOwner(p *Profile, s Sample, tests map[string]*TestProfile) string {
	for i := len(s.LocationIDs) - 1; i >= 0; i-- {
		loc := locationByID(p, s.LocationIDs[i])
		if loc == nil {
			continue
		}
		for j := len(loc.Lines) - 1; j >= 0; j-- {
			if head, ok := testFrame(functionName(p, loc.Lines[j].FuncID)); ok && tests[head] != nil {
				return head
			}
		}
	}
	return ""
}

func testFrame(f string) (string, bool) {
	if strings.ContainsRune(f, '(') {
		return "", false
	}
	f = f[strings.LastIndex(f, "/")+1:]
	i := strings.Index(f, ".")
	if i < 0 {
		return "", false
	}
	f = f[i+1:]
	if j := strings.IndexAny(f, ".-"); j >= 0 {
		f = f[:j]
	}
	return f, true
}

func locationByID(p *Profile, id uint64) *Location {
	if i := int(id) - 1; i >= 0 && i < len(p.Locations) && p.Locations[i].ID == id {
		return p.Locations[i]
	}
	for _, l := range p.Locations {
		if l.ID == id {
			return l
		}
	}
	return nil
}

func functionName(p *Profile, id uint64) string {
	if i := int(id) - 1; i >= 0 && i < len(p.Functions) && p.Functions[i].ID == id {
		return p.Functions[i].Name
	}
	for _, f := range p.Functions {
		if f.ID == id {
			return f.Name
		}
	}
	return ""
}

func prettyBlock(b *strings.Builder, t *TestProfile) {
	prettyDelay(b, "block", t.BlockNanos, t.TopBlock)
	prettyDelay(b, "mutex", t.MutexNanos, t.TopMutex)
}

func prettyDelay(b *strings.Builder, word string, ns int64, top []FuncStat) {
	if ns <= 0 {
		return
	}
	fmt.Fprintf(b, "  %s %9.1fms\n", word, nsMS(ns))
	for _, s := range headOf(top, prettyTop) {
		fmt.Fprintf(b, "  %s flat %8.1fms cum %8.1fms  %s\n", word, nsMS(s.Flat), nsMS(s.Cum), s.Name)
	}
}

func aiBlock(b *strings.Builder, t *TestProfile) {
	aiDelay(b, "block", t.ID(), t.TopBlock)
	aiDelay(b, "mutex", t.ID(), t.TopMutex)
}

func aiDelay(b *strings.Builder, word, id string, top []FuncStat) {
	for _, s := range top {
		fmt.Fprintf(b, "k=%s t=%s fn=%s flat=%.1f cum=%.1f\n", word, aiValue(id), aiValue(s.Name), nsMS(s.Flat), nsMS(s.Cum))
	}
}
