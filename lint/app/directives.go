package app

import (
	"bytes"
	"fmt"
	"go/token"
	"io"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/versatile-sh/vxc/kit/config"
	"github.com/versatile-sh/vxc/kit/nolint"
	"github.com/versatile-sh/vxc/kit/port"
	"github.com/versatile-sh/vxc/lint/coverage"
	"github.com/versatile-sh/vxc/lint/rules"
	"github.com/versatile-sh/vxc/lint/typedapi"
)

type tracked struct {
	idx  *nolint.Index
	path string
	name string
	src  []byte
}

type ledger struct {
	mu    sync.Mutex
	files map[string]*tracked
	known func(string) bool
}

func newLedger(known func(string) bool) *ledger {
	return &ledger{files: map[string]*tracked{}, known: known}
}

const unknownRule = "nolint-unknown-linters"

var golangciLinters = sync.OnceValue(func() map[string]bool {
	known := map[string]bool{"typecheck": true}
	if inv, err := coverage.Load(); err == nil {
		for _, l := range inv.Linters {
			known[l.Name] = true
		}
	}
	return known
})

func nolintNames(d *delegation) func(string) bool {
	if d == nil {
		return nil
	}
	known, plugins := golangciLinters(), pluginLinters(d)
	return func(name string) bool { return known[name] || slices.Contains(plugins, name) }
}

func (l *ledger) restrict(idx *nolint.Index) {
	if l.known != nil {
		idx.Restrict(l.known)
	}
}

func (l *ledger) scans(src []byte) bool {
	return l.known != nil && bytes.Contains(src, []byte("nolint"))
}

func withUnknown(found []port.Finding, idx *nolint.Index, path string, issued bool) []port.Finding {
	if !issued {
		return found
	}
	names, reset := idx.Unknown()
	if len(names) == 0 && !reset {
		return found
	}
	msg := strings.Join(names, ",")
	if reset {
		msg = "!" + msg
	}
	return append(found, port.Finding{Pos: token.Position{Filename: path, Line: 1, Column: 1}, Rule: unknownRule, Message: msg})
}

func takeUnknown(found []port.Finding, errOut io.Writer) []port.Finding {
	byFile := map[string]string{}
	kept := slices.DeleteFunc(found, func(f port.Finding) bool {
		if f.Rule != unknownRule {
			return false
		}
		byFile[f.Pos.Filename] = f.Message
		return true
	})
	var names []string
	for _, file := range slices.Sorted(maps.Keys(byFile)) {
		msg, reset := strings.CutPrefix(byFile[file], "!")
		if reset {
			names = names[:0]
		}
		if msg != "" {
			names = append(names, strings.Split(msg, ",")...)
		}
	}
	if len(names) > 0 {
		slices.Sort(names)
		fmt.Fprintf(errOut, "level=warning msg=\"[runner/nolint_filter] Found unknown linters in //nolint directives: %s\"\n", strings.Join(slices.Compact(names), ", "))
	}
	return kept
}

func ledgerKey(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}
	return filepath.Clean(path)
}

func (l *ledger) put(path, name string, src []byte, idx *nolint.Index) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.files[ledgerKey(path)] = &tracked{idx: idx, path: path, name: name, src: src}
}

func (l *ledger) index(path string) *nolint.Index {
	l.mu.Lock()
	defer l.mu.Unlock()
	if t := l.files[ledgerKey(path)]; t != nil {
		return t.idx
	}
	return nil
}

func judgeNolint(led *ledger, cfg *rules.Config, analyzers []typedapi.Entry, chosen []port.SyntaxRule, formatters []string, complete bool, broken []string) []port.Finding {
	running := append(typedRunning(analyzers), formatters...)
	for _, r := range chosen {
		running = append(running, r.Name())
	}
	return led.judge(cfg, running, complete, broken)
}

func judging(cfg *rules.Config) bool {
	return cfg != nil && (cfg.Level(nolint.Unused, "") != config.Off || slices.Contains(cfg.OptionRules(), nolint.Unused))
}

func linterActive(cfg *rules.Config, rel string, running []string) func(string) bool {
	return func(linter string) bool {
		if linter == "typecheck" || linter == "nolintlint" {
			return true
		}
		for _, r := range append([]string{linter}, nolint.Resolve(linter)...) {
			if slices.Contains(running, r) && cfg.Level(r, rel) != config.Off {
				return true
			}
		}
		return false
	}
}

func inDirs(path string, dirs []string) bool {
	if len(dirs) == 0 {
		return false
	}
	return slices.Contains(dirs, filepath.Dir(ledgerKey(path)))
}

func (l *ledger) judge(cfg *rules.Config, running []string, complete bool, broken []string) []port.Finding {
	l.mu.Lock()
	defer l.mu.Unlock()
	keys := make([]string, 0, len(l.files))
	for k := range l.files {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	var out []port.Finding
	for _, k := range keys {
		t := l.files[k]
		rel := cfg.Rel(t.path)
		if cfg.Level(nolint.Unused, rel) == config.Off || inDirs(t.path, broken) {
			continue
		}
		active := linterActive(cfg, rel, running)
		opts := cfg.OptionsFor(rel).Nolint
		found := t.idx.Judge(opts, active, complete)
		for i := range found {
			found[i].Pos.Filename = t.name
		}
		out = append(out, severities(cfg, rel, t.path, t.src, levelled(cfg, rel, dropExcluded(cfg, rel, t.path, t.src, found)))...)
		out = withUnknown(out, t.idx, t.name, l.known != nil && t.idx.Candidates(opts, active))
	}
	return out
}
