package app

import (
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/versatile-sh/vxc/test/cost"
	"github.com/versatile-sh/vxc/test/recovery"
)

const (
	maxRunningRows  = 8
	maxFailureRows  = 5
	redrawEvery     = 200 * time.Millisecond
	ansiBold        = "\x1b[1m"
	ansiDim         = "\x1b[2m"
	ansiRed         = "\x1b[31m"
	ansiReset       = "\x1b[0m"
	ansiHideCursor  = "\x1b[?25l"
	ansiShowCursor  = "\x1b[?25h"
	ansiEraseBelow  = "\x1b[J"
	ansiEraseToEOL  = "\x1b[K"
	defaultTermCols = 80
)

// ViewModel is what the live view shows: the run header, what is running, the counts and the failures so far.
type ViewModel struct {
	Base     string
	Selected int
	Total    int
	Workers  int
	Start    time.Time
	Running  map[string]time.Time
	Costs    map[string]float64
	Pending  []string
	Done     int
	Failed   int
	Cached   int
	Failures []string
}

type viewRow struct {
	text  string
	style string
}

func truncate(s string, width int) string {
	if width <= 0 || utf8.RuneCountInString(s) <= width {
		return s
	}
	r := []rune(s)
	if width == 1 {
		return string(r[:1])
	}
	return string(r[:width-1]) + "~"
}

func seconds(d time.Duration) string {
	return fmt.Sprintf("%.1fs", d.Seconds())
}

func (m ViewModel) eta(now time.Time) string {
	left, known := 0.0, false
	for _, p := range m.Pending {
		if c, ok := m.Costs[p]; ok {
			left += c
			known = true
		}
	}
	for p, at := range m.Running {
		if c, ok := m.Costs[p]; ok {
			left += max(0, c-now.Sub(at).Seconds())
			known = true
		}
	}
	if !known {
		return "eta ?"
	}
	return "eta " + seconds(time.Duration(left/float64(max(1, m.Workers))*float64(time.Second)))
}

// Render returns the lines of the live view for a terminal width, with ANSI styling when color is true.
func (m ViewModel) Render(width int, now time.Time, color bool) []string {
	rows := []viewRow{{fmt.Sprintf("vxtest  base %s  selected %d of %d packages", m.Base, m.Selected, m.Total), ansiBold}}
	rows = append(rows, viewRow{fmt.Sprintf("done %d/%d  failed %d  cached %d  %s  elapsed %s", m.Done, m.Selected, m.Failed, m.Cached, m.eta(now), seconds(now.Sub(m.Start))), ""})
	names := make([]string, 0, len(m.Running))
	for p := range m.Running {
		names = append(names, p)
	}
	slices.SortFunc(names, func(a, b string) int {
		if c := m.Running[a].Compare(m.Running[b]); c != 0 {
			return c
		}
		return strings.Compare(a, b)
	})
	for i, p := range names {
		if i == maxRunningRows {
			rows = append(rows, viewRow{fmt.Sprintf("  and %d more running", len(names)-maxRunningRows), ansiDim})
			break
		}
		rows = append(rows, viewRow{fmt.Sprintf("  running  %s  %s", p, seconds(now.Sub(m.Running[p]))), ansiDim})
	}
	shown := m.Failures
	if len(shown) > maxFailureRows {
		shown = shown[len(shown)-maxFailureRows:]
		rows = append(rows, viewRow{fmt.Sprintf("  %d earlier failures", len(m.Failures)-maxFailureRows), ansiRed})
	}
	for _, f := range shown {
		rows = append(rows, viewRow{"  FAIL  " + f, ansiRed})
	}
	out := make([]string, len(rows))
	for i, r := range rows {
		line := truncate(r.text, width)
		if color && r.style != "" {
			line = r.style + line + ansiReset
		}
		out[i] = line
	}
	return out
}

type tui struct {
	out   *os.File
	mu    sync.Mutex
	m     ViewModel
	drawn int
	color bool
	quit  chan struct{}
	ended chan struct{}
	guard recovery.Guard
}

func useTUI(o options, rf goFlags, stdout, stderr io.Writer, getenv func(string) string, isTTY func(*os.File) bool) bool {
	if o.noTUI || rf.json || o.format != "text" || o.rec != nil && o.rec.agent {
		return false
	}
	if getenv("CI") != "" || getenv("GITHUB_ACTIONS") != "" || getenv("TERM") == "dumb" {
		return false
	}
	so, ok1 := stdout.(*os.File)
	se, ok2 := stderr.(*os.File)
	if !ok1 || !ok2 {
		return false
	}
	return isTTY(so) && isTTY(se)
}

func fileIsTTY(f *os.File) bool {
	_, ok := termWidth(f)
	return ok
}

func startTUI(out *os.File, o options, selected, total int, book *cost.Book, pending []string) *tui {
	costs := map[string]float64{}
	for _, p := range pending {
		if e, ok := book.Get(p); ok {
			costs[p] = e.Seconds
		}
	}
	base := o.base
	if o.since != "" {
		base = o.since
	}
	t := &tui{out: out, color: o.env.get("NO_COLOR") == "", quit: make(chan struct{}), ended: make(chan struct{})}
	t.m = ViewModel{Base: base, Selected: selected, Total: total, Workers: max(1, o.res.workers(0, false)), Start: time.Now(), Running: map[string]time.Time{}, Costs: costs, Pending: slices.Clone(pending)}
	fmt.Fprint(out, ansiHideCursor)
	t.mu.Lock()
	t.draw()
	t.mu.Unlock()
	go func() {
		defer t.guard.Done(func() { close(t.ended) })
		tick := time.NewTicker(redrawEvery)
		defer tick.Stop()
		for {
			select {
			case <-tick.C:
				t.mu.Lock()
				t.draw()
				t.mu.Unlock()
			case <-t.quit:
				return
			}
		}
	}()
	return t
}

func (t *tui) draw() {
	w, _ := termWidth(t.out)
	if w <= 0 {
		w = defaultTermCols
	}
	var b strings.Builder
	t.erase(&b)
	lines := t.m.Render(w, time.Now(), t.color)
	for _, l := range lines {
		b.WriteString(l + ansiEraseToEOL + "\n")
	}
	t.drawn = len(lines)
	_, _ = io.WriteString(t.out, b.String())
}

func (t *tui) erase(b *strings.Builder) {
	if t.drawn > 0 {
		fmt.Fprintf(b, "\x1b[%dA\r%s", t.drawn, ansiEraseBelow)
		t.drawn = 0
	}
}

func (t *tui) start(pkg string) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.m.Running[pkg] = time.Now()
	t.m.Pending = slices.DeleteFunc(t.m.Pending, func(p string) bool { return p == pkg })
}

func (t *tui) finish(pkg string, r outcome) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.m.Running, pkg)
	t.m.Pending = slices.DeleteFunc(t.m.Pending, func(p string) bool { return p == pkg })
	t.m.Done++
	if strings.Contains(r.summary, "(cached)") {
		t.m.Cached++
	}
	if !r.failed {
		return
	}
	t.m.Failed++
	var names []string
	for _, e := range events(r.output) {
		if e.Action == "fail" && e.Test != "" && !strings.Contains(e.Test, "/") {
			names = append(names, e.Test)
		}
	}
	label := pkg
	if len(names) > 0 {
		label += "  " + strings.Join(names, " ")
	}
	t.m.Failures = append(t.m.Failures, label)
}

type tuiWriter struct {
	t *tui
	w io.Writer
}

func (t *tui) wrap(w io.Writer) io.Writer { return tuiWriter{t: t, w: w} }

func (w tuiWriter) Write(b []byte) (int, error) {
	w.t.mu.Lock()
	defer w.t.mu.Unlock()
	var wipe strings.Builder
	w.t.erase(&wipe)
	_, _ = io.WriteString(w.t.out, wipe.String())
	n, err := w.w.Write(b)
	w.t.draw()
	return n, err
}

func (t *tui) stop() {
	if t == nil {
		return
	}
	close(t.quit)
	<-t.ended
	t.guard.Rethrow()
	t.mu.Lock()
	defer t.mu.Unlock()
	var b strings.Builder
	t.erase(&b)
	b.WriteString(ansiShowCursor)
	_, _ = io.WriteString(t.out, b.String())
}
