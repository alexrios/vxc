// Package cost records what each package's test run cost (seconds and peak memory) and schedules runs with it:
// longest first, within a worker count and a memory budget.
package cost

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/vxc/test/recovery"
)

// Entry is the last measured run of one package: wall and CPU seconds, peak resident KiB, the source key of a failed run,
// whether a split run failed and, for a package that ran a setuid binary under the spawn tracer, Privileged and how many runs since then went untraced (Untraced).
type Entry struct {
	Seconds     float64 `json:"seconds"`
	CPUSeconds  float64 `json:"cpu_seconds,omitempty"`
	RSSKiB      int64   `json:"rss_kib"`
	FailedKey   string  `json:"failed_key,omitempty"`
	SplitFailed bool    `json:"split_failed,omitempty"`
	Privileged  bool    `json:"privileged,omitempty"`
	Untraced    int     `json:"untraced,omitempty"`
}

// TestEntry is what the runs of one test recorded: the last wall seconds and how many runs passed and failed.
type TestEntry struct {
	Seconds float64 `json:"seconds"`
	Passes  int     `json:"passes"`
	Fails   int     `json:"fails"`
}

// Book holds the entries of one repository, per package and per test (package and test name joined by a space),
// read from and saved to a file under the cache directory.
type Book struct {
	path     string
	mu       sync.Mutex
	Saved    int64 `json:"saved,omitempty"`
	now      func() time.Time
	gen      string
	sharded  bool
	shard    string
	recorded map[string]bool
	Entries  map[string]Entry     `json:"entries"`
	Tests    map[string]TestEntry `json:"tests"`
}

type file struct {
	Saved   int64                `json:"saved,omitempty"`
	Gen     string               `json:"gen,omitempty"`
	Entries map[string]Entry     `json:"entries"`
	Tests   map[string]TestEntry `json:"tests"`
}

func bookBase(dir, root string) string {
	sum := sha256.Sum256([]byte(root))
	return filepath.Join(dir, "costs", hex.EncodeToString(sum[:]))
}

func readFile(path string) (file, bool) {
	var f file
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil || json.Unmarshal(raw, &f) != nil {
		return file{}, false
	}
	return f, true
}

func newBook(files []file) *Book {
	slices.SortStableFunc(files, func(a, b file) int {
		switch {
		case a.Saved < b.Saved:
			return -1
		case a.Saved > b.Saved:
			return 1
		}
		return 0
	})
	b := &Book{Entries: map[string]Entry{}, Tests: map[string]TestEntry{}, recorded: map[string]bool{}}
	for _, f := range files {
		maps.Copy(b.Entries, f.Entries)
		maps.Copy(b.Tests, f.Tests)
	}
	return b
}

// Later starts open at once and returns a function that waits for its book, so the read overlaps the work before the
// first use; every call returns the same book.
func Later(open func() *Book) func() *Book {
	done := make(chan struct{})
	var b *Book
	var guard recovery.Guard
	go func() {
		defer guard.Done(func() { close(done) })
		b = open()
	}()
	return func() *Book {
		<-done
		guard.Rethrow()
		return b
	}
}

// OpenLater starts reading the book of the repository at root from dir at once; see Later.
func OpenLater(dir, root string) func() *Book {
	return Later(func() *Book { return Open(dir, root) })
}

// Open reads the book of the repository at root from dir, unsharded and shard books merged, the newest record of a
// package winning; a missing or unreadable book is empty, and with no dir the book lives in memory.
func Open(dir, root string) *Book {
	if dir == "" {
		return newBook(nil)
	}
	base := bookBase(dir, root)
	var files []file
	if f, ok := readFile(base + ".json"); ok {
		files = append(files, f)
	}
	shards, _ := filepath.Glob(base + ".shard-*.json")
	for _, p := range shards {
		if f, ok := readFile(p); ok {
			files = append(files, f)
		}
	}
	b := newBook(files)
	b.path = base + ".json"
	return b
}

// OpenShard reads the book for shard i of n of generation gen, such as a revision, without what shards of gen saved,
// so all of them split the packages alike; Save writes this shard's own records to a file of its own.
func OpenShard(dir, root, gen string, i, n int) *Book {
	if dir == "" {
		return newBook(nil)
	}
	base := bookBase(dir, root)
	var files []file
	if f, ok := readFile(base + ".json"); ok {
		files = append(files, f)
	}
	shards, _ := filepath.Glob(base + ".shard-*.json")
	for _, p := range shards {
		if f, ok := readFile(p); ok && f.Gen != gen {
			files = append(files, f)
		}
	}
	b := newBook(files)
	sum := sha256.Sum256([]byte(gen))
	b.shard = fmt.Sprintf("%s.shard-%dof%d", base, i, n)
	b.path = b.shard + "-" + hex.EncodeToString(sum[:6]) + ".json"
	b.gen, b.sharded = gen, true
	return b
}

const keptGenerations = 4

// Clock sets the clock that orders saved books, so the newest record of a package wins on read; without one, records
// of one package in two books are ordered arbitrarily.
func (b *Book) Clock(now func() time.Time) *Book {
	b.now = now
	return b
}

func (b *Book) stamp() int64 {
	if b.now == nil {
		return 0
	}
	return b.now().UnixNano()
}

// Record sets the entry of pkg.
func (b *Book) Record(pkg string, e Entry) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.Entries[pkg] = e
	b.recorded["e "+pkg] = true
}

// RecordTest adds one run of test in pkg: its seconds and whether it passed.
func (b *Book) RecordTest(pkg, test string, seconds float64, passed bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	e := b.Tests[pkg+" "+test]
	e.Seconds = seconds
	if passed {
		e.Passes++
	} else {
		e.Fails++
	}
	b.Tests[pkg+" "+test] = e
	b.recorded["t "+pkg+" "+test] = true
}

// Failing returns the source key of the last run of every package whose last run failed.
func (b *Book) Failing() map[string]string {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := map[string]string{}
	for pkg, e := range b.Entries {
		if e.FailedKey != "" {
			out[pkg] = e.FailedKey
		}
	}
	return out
}

// Get returns the entry of pkg.
func (b *Book) Get(pkg string) (Entry, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	e, ok := b.Entries[pkg]
	return e, ok
}

// Save writes the book by rename, so a concurrent reader never sees a partial file.
func (b *Book) Save() error {
	if b.path == "" {
		return nil
	}
	b.mu.Lock()
	var raw []byte
	var err error
	if b.sharded {
		out := file{Saved: b.stamp(), Gen: b.gen, Entries: map[string]Entry{}, Tests: map[string]TestEntry{}}
		for k := range b.recorded {
			if pkg, ok := strings.CutPrefix(k, "e "); ok {
				out.Entries[pkg] = b.Entries[pkg]
			} else if t, ok := strings.CutPrefix(k, "t "); ok {
				out.Tests[t] = b.Tests[t]
			}
		}
		raw, err = json.Marshal(out)
	} else {
		b.Saved = b.stamp()
		raw, err = b.encode()
	}
	b.mu.Unlock()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(b.path), 0o750); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(b.path), ".tmp-*")
	if err != nil {
		return err
	}
	_, werr := tmp.Write(raw)
	if cerr := tmp.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		return errors.Join(werr, os.Remove(tmp.Name()))
	}
	if err := os.Rename(tmp.Name(), b.path); err != nil {
		return err
	}
	if b.sharded {
		b.prune()
	}
	return nil
}

func (b *Book) prune() {
	old, _ := filepath.Glob(b.shard + "-*.json")
	type aged struct {
		path  string
		saved int64
	}
	var files []aged
	for _, p := range old {
		if f, ok := readFile(p); ok && p != b.path {
			files = append(files, aged{p, f.Saved})
		}
	}
	slices.SortFunc(files, func(x, y aged) int { return cmp.Compare(y.saved, x.saved) })
	for _, f := range files[min(keptGenerations-1, len(files)):] {
		_ = os.Remove(f.path)
	}
}

const encodeChunk = 512

func (b *Book) encode() ([]byte, error) {
	if len(b.Tests) < 2*encodeChunk {
		return json.Marshal(b)
	}
	keys := make([]string, 0, len(b.Tests))
	for k := range b.Tests {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	parts := make([][]byte, (len(keys)+encodeChunk-1)/encodeChunk)
	errs := make([]error, len(parts)+1)
	var entries []byte
	var wg recovery.Group
	wg.Spawn(func() {
		entries, errs[len(parts)] = json.Marshal(b.Entries)
	})
	for i := range parts {
		wg.Spawn(func() {
			slice := keys[i*encodeChunk : min((i+1)*encodeChunk, len(keys))]
			part := make(map[string]TestEntry, len(slice))
			for _, k := range slice {
				part[k] = b.Tests[k]
			}
			parts[i], errs[i] = json.Marshal(part)
		})
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	out := []byte("{")
	if b.Saved != 0 {
		out = append(out, `"saved":`+strconv.FormatInt(b.Saved, 10)+","...)
	}
	out = append(append(out, `"entries":`...), entries...)
	out = append(out, `,"tests":{`...)
	for i, p := range parts {
		if i > 0 {
			out = append(out, ',')
		}
		out = append(out, p[1:len(p)-1]...)
	}
	return append(out, "}}"...), nil
}

// Share is the recorded seconds of the selected packages and of all, and how many of all have a record.
func (b *Book) Share(selected, all []string) (sel, total float64, known int) {
	in := map[string]bool{}
	for _, p := range selected {
		in[p] = true
	}
	for _, p := range all {
		e, ok := b.Get(p)
		if !ok {
			continue
		}
		known++
		total += e.Seconds
		if in[p] {
			sel += e.Seconds
		}
	}
	return sel, total, known
}

// Schedule runs run(i) for every job, at most workers at once and, while anything runs, within budgetKiB of the
// recorded peak memory (0: no budget); jobs start longest recorded run first, unknown ones before them.
func (b *Book) Schedule(jobs []string, workers int, budgetKiB int64, run func(i int)) {
	ready := make(chan int, len(jobs))
	for i := range jobs {
		ready <- i
	}
	close(ready)
	b.Stream(jobs, ready, workers, budgetKiB, run)
}

// Stream is Schedule for jobs that become ready over time: each index received from ready joins the queue, and a
// free worker takes the queued job Schedule would start first; it returns once ready is closed and every job ran.
func (b *Book) Stream(jobs []string, ready <-chan int, workers int, budgetKiB int64, run func(i int)) {
	var queue []int
	finished := make(chan int64)
	var guard recovery.Guard
	running, used := 0, int64(0)
	for ready != nil || len(queue) > 0 || running > 0 {
		for drained := false; ready != nil && !drained; {
			select {
			case i, ok := <-ready:
				if !ok {
					ready = nil
					break
				}
				queue = append(queue, i)
			default:
				drained = true
			}
		}
		if ready == nil && len(queue) == 0 && running == 0 {
			break
		}
		if len(queue) > 0 && running < workers {
			k := b.first(jobs, queue)
			e, _ := b.Get(jobs[queue[k]])
			if budgetKiB <= 0 || running == 0 || used+e.RSSKiB <= budgetKiB {
				i := queue[k]
				queue = slices.Delete(queue, k, k+1)
				running++
				used += e.RSSKiB
				go func() {
					defer guard.Done(func() { finished <- e.RSSKiB })
					run(i)
				}()
				continue
			}
		}
		select {
		case i, ok := <-ready:
			if !ok {
				ready = nil
				continue
			}
			queue = append(queue, i)
		case rss := <-finished:
			running--
			used -= rss
		}
	}
	guard.Rethrow()
}

func (b *Book) first(jobs []string, queue []int) int {
	best := 0
	for k := 1; k < len(queue); k++ {
		if b.before(jobs[queue[k]], jobs[queue[best]]) || !b.before(jobs[queue[best]], jobs[queue[k]]) && queue[k] < queue[best] {
			best = k
		}
	}
	return best
}

func (b *Book) before(x, y string) bool {
	return b.Compare(x, y) < 0
}

// Compare orders two packages for starting: a package without a record first, as it may be the longest, then the
// longer recorded run; equal ones compare 0.
func (b *Book) Compare(x, y string) int {
	ex, okx := b.Get(x)
	ey, oky := b.Get(y)
	switch {
	case okx != oky && !okx:
		return -1
	case okx != oky:
		return 1
	case ex.Seconds > ey.Seconds:
		return -1
	case ex.Seconds < ey.Seconds:
		return 1
	}
	return 0
}

// Shard returns the packages of shard i of n (1-based): longest recorded run first, each to the least loaded shard,
// ties to the lower shard; a package without a record weighs the mean of the recorded ones, or 1 s.
func (b *Book) Shard(pkgs []string, i, n int) []string {
	weight := map[string]float64{}
	var sum float64
	var known int
	for _, p := range pkgs {
		if e, ok := b.Get(p); ok {
			weight[p] = e.Seconds
			sum += e.Seconds
			known++
		}
	}
	mean := 1.0
	if known > 0 && sum > 0 {
		mean = sum / float64(known)
	}
	order := slices.Clone(pkgs)
	w := func(p string) float64 {
		if v, ok := weight[p]; ok {
			return v
		}
		return mean
	}
	slices.SortStableFunc(order, func(x, y string) int {
		switch wx, wy := w(x), w(y); {
		case wx > wy:
			return -1
		case wx < wy:
			return 1
		}
		return strings.Compare(x, y)
	})
	load := make([]float64, n)
	var out []string
	for _, p := range order {
		k := slices.Index(load, slices.Min(load))
		load[k] += w(p)
		if k == i-1 {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return out
}

// TopLevelSeconds returns the last wall seconds of every top-level test recorded for pkg.
func (b *Book) TopLevelSeconds(pkg string) map[string]float64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := map[string]float64{}
	for k, e := range b.Tests {
		if name, ok := strings.CutPrefix(k, pkg+" "); ok && !strings.Contains(name, "/") {
			out[name] = e.Seconds
		}
	}
	return out
}
