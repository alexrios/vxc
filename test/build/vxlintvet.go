package build

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/vxc/test/recovery"
)

const (
	vxlintWorkerCommand = "typed-worker"
	vxlintEngine        = "vxlint"
	stderrKept          = 2048
)

var workerSilence = 20 * time.Second

var workerOutput = func(out io.Reader) io.Reader { return out }

type exportsMessage struct{ Exports map[string]string }

type vxlintRequest struct {
	Root     string
	Patterns []string
	Cwd      string
	Names    []string
	Loader   string
	Environ  []string
	CacheDir string
	NoCache  bool
	Remote   string
	Tags     []string

	ExportsLate bool `json:",omitempty"`
}

type vxlintFacts struct {
	Dir, Remote string
	Tags        []string
	LateExports bool
}

type vxlintFinding struct {
	Pos struct {
		Filename     string
		Line, Column int
	}
	Rule, Message string
}

type vxlintReply struct {
	Outcome struct {
		Findings []vxlintFinding
		Errors   []string
		Broken   []string
	}
	Err  string
	Beat bool
}

type vxlintRun struct {
	done     chan struct{}
	findings []vxlintFinding
	broken   map[string]bool
	err      error
	exports  chan map[string]string
	provided sync.Once
}

func (r *vxlintRun) provideExports(files map[string]string) {
	if r == nil || r.exports == nil {
		return
	}
	r.provided.Do(func() { r.exports <- files })
}

type tail struct {
	mu  sync.Mutex
	buf []byte
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if len(t.buf) > stderrKept {
		t.buf = t.buf[len(t.buf)-stderrKept:]
	}
	return len(p), nil
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return strings.TrimSpace(string(t.buf))
}

func vetAnalyzerNames(flags []string) []string {
	names := make([]string, 0, len(flags))
	for _, f := range flags {
		names = append(names, strings.TrimPrefix(f, "-"))
	}
	slices.Sort(names)
	return slices.Compact(names)
}

func vxlintNames(v Vet, paths []string) []string {
	names := vetAnalyzerNames(v.Flags)
	if v.Explicit || !slices.ContainsFunc(paths, mayBeStandard) {
		return names
	}
	all := slices.Concat(names, gorootNames(v))
	slices.Sort(all)
	return slices.Compact(all)
}

func mayBeStandard(importPath string) bool {
	first, _, _ := strings.Cut(importPath, "/")
	return !strings.Contains(first, ".")
}

func gorootNames(v Vet) []string {
	var off []string
	for _, f := range v.GorootFlags {
		if n, ok := strings.CutSuffix(strings.TrimPrefix(f, "-"), "=false"); ok {
			off = append(off, n)
		}
	}
	names := slices.DeleteFunc(slices.Clone(v.Analyzers), func(a string) bool { return slices.Contains(off, a) })
	slices.Sort(names)
	return names
}

func startVxlint(ctx context.Context, exe, dir string, env []string, patterns, names []string) *vxlintRun {
	return startVxlintWith(ctx, exe, dir, env, patterns, names, vxlintFacts{})
}

func startVxlintWith(ctx context.Context, exe, dir string, env []string, patterns, names []string, facts vxlintFacts) *vxlintRun {
	run := &vxlintRun{done: make(chan struct{})}
	if facts.LateExports {
		run.exports = make(chan map[string]string, 1)
	}
	go func() {
		defer recovery.Done(ctx, func() { close(run.done) })
		run.err = errors.New("vxlint worker panicked")
		var broken []string
		run.findings, broken, run.err = askVxlint(ctx, exe, dir, env, patterns, names, facts, run.exports)
		run.broken = make(map[string]bool, len(broken))
		for _, b := range broken {
			run.broken[b] = true
		}
	}()
	return run
}

func askVxlint(ctx context.Context, exe, dir string, env []string, patterns, names []string, facts vxlintFacts, exports <-chan map[string]string) ([]vxlintFinding, []string, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, vxlintWorkerCommand)
	cmd.Dir, cmd.Env = dir, env
	var stderr tail
	cmd.Stderr = &stderr
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, nil, fmt.Errorf("vxlint worker %s: %w", exe, err)
	}
	reaped := make(chan error, 1)
	replies := make(chan vxlintReply, 4)
	drained := make(chan struct{})
	answers := bufio.NewReader(workerOutput(out))
	go func() {
		defer recovery.Done(ctx, func() { close(replies) })
		defer close(drained)
		dec := json.NewDecoder(answers)
		for {
			var r vxlintReply
			if err := dec.Decode(&r); err != nil {
				return
			}
			select {
			case replies <- r:
			case <-ctx.Done():
				return
			}
		}
	}()
	waitErr := errors.New("vxlint worker wait panicked")
	go func() {
		defer recovery.Done(ctx, func() { reaped <- waitErr })
		awaitReader(ctx, drained)
		waitErr = cmd.Wait()
	}()
	req := vxlintRequest{Root: dir, Patterns: patterns, Cwd: dir, Names: names, Loader: "kit", Environ: env, CacheDir: facts.Dir, NoCache: facts.Dir == "", Remote: facts.Remote, Tags: facts.Tags, ExportsLate: exports != nil}
	if err := json.NewEncoder(in).Encode(req); err != nil {
		return nil, nil, fmt.Errorf("vxlint worker %s: %w", exe, err)
	}
	if exports == nil {
		_ = in.Close()
	} else {
		go func() {
			defer recovery.Done(ctx, func() { _ = in.Close() })
			select {
			case files := <-exports:
				if len(files) > 0 {
					_ = json.NewEncoder(in).Encode(exportsMessage{Exports: files})
				}
			case <-ctx.Done():
			}
		}()
	}
	silence := time.NewTimer(workerSilence)
	defer silence.Stop()
	for {
		select {
		case r, ok := <-replies:
			if !ok {
				return nil, nil, exited(exe, <-reaped, &stderr)
			}
			if r.Beat {
				silence.Reset(workerSilence)
				continue
			}
			if r.Err != "" {
				return nil, nil, fmt.Errorf("%w: vxlint worker: %s", ErrUnsupported, r.Err)
			}
			if len(r.Outcome.Errors) > 0 {
				return nil, nil, fmt.Errorf("%w: vxlint could not check the packages: %s", ErrUnsupported, strings.Join(r.Outcome.Errors, "; "))
			}
			return r.Outcome.Findings, r.Outcome.Broken, nil
		case <-silence.C:
			cancel()
			return nil, nil, fmt.Errorf("vxlint worker %s went silent for %s and was stopped", exe, workerSilence)
		case <-ctx.Done():
			return nil, nil, ctx.Err()
		}
	}
}

func awaitReader(ctx context.Context, drained <-chan struct{}) {
	select {
	case <-drained:
	case <-ctx.Done():
	}
}

func exited(exe string, waitErr error, stderr *tail) error {
	msg := "exited before it answered"
	if waitErr != nil {
		msg = fmt.Sprintf("died before it answered (%v)", waitErr)
	}
	if s := stderr.String(); s != "" {
		msg += ": " + s
	}
	return fmt.Errorf("vxlint worker %s %s", exe, msg)
}

func (r *vxlintRun) anyBroken() error {
	<-r.done
	for name := range r.broken {
		return fmt.Errorf("%w: vxlint could not check %s", ErrUnsupported, name)
	}
	return nil
}

func (r *vxlintRun) brokenUnder(target string, deps []string) error {
	<-r.done
	for _, name := range append([]string{target}, deps...) {
		if r.broken[name] {
			return fmt.Errorf("%w: vxlint could not check %s, which %s needs", ErrUnsupported, name, target)
		}
	}
	return nil
}

func (r *vxlintRun) findingsOf(files map[string]bool, rules []string) ([]vxlintFinding, error) {
	<-r.done
	if r.err != nil {
		return nil, r.err
	}
	var mine []vxlintFinding
	for _, f := range r.findings {
		if files[f.Pos.Filename] && (rules == nil || slices.Contains(rules, f.Rule)) {
			mine = append(mine, f)
		}
	}
	slices.SortStableFunc(mine, func(a, b vxlintFinding) int {
		return strings.Compare(a.Rule, b.Rule)
	})
	return mine, nil
}

func (r *vxlintRun) outputOf(files map[string]bool, rules []string) (string, error) {
	mine, err := r.findingsOf(files, rules)
	if err != nil {
		return "", err
	}
	var sb strings.Builder
	for _, f := range mine {
		fmt.Fprintf(&sb, "%s:%d:%d: %s\n", f.Pos.Filename, f.Pos.Line, f.Pos.Column, f.Message)
	}
	return sb.String(), nil
}

func vetTargets(deps map[string]listed, p Package) (targets []string, variant string, err error) {
	name := p.ImportPath + " [" + p.ImportPath + ".test]"
	if _, ok := deps[name]; ok {
		targets, variant = append(targets, name), name
	} else if l, ok := deps[p.ImportPath]; ok && len(l.GoFiles) > 0 {
		targets = append(targets, p.ImportPath)
	}
	if x := p.ImportPath + "_test [" + p.ImportPath + ".test]"; len(p.XTestGoFiles) > 0 {
		if _, ok := deps[x]; !ok {
			return nil, "", fmt.Errorf("%w: external test package %s was not listed", ErrUnsupported, x)
		}
		targets = append(targets, x)
	}
	return targets, variant, nil
}

func (b *Batch) vetRules(l listed) []string {
	switch {
	case b.vet == nil || b.vet.Explicit && len(b.vet.Flags) == 0:
		return nil
	case l.Goroot && !b.vet.Explicit:
		return gorootNames(*b.vet)
	}
	return vetAnalyzerNames(b.vet.Flags)
}

func (b *Batch) vxlintVet(p Package) error {
	if !VxlintVets(p) {
		return fmt.Errorf("%w: vet of files that are not Go", ErrUnsupported)
	}
	deps := b.deps
	if tests, err := b.tests(); err == nil {
		deps = make(map[string]listed, len(b.deps)+len(tests))
		for k, l := range b.deps {
			deps[k] = l
		}
		for k, l := range tests {
			if _, ok := deps[k]; !ok {
				deps[k] = l
			}
		}
	}
	targets, _, err := vetTargets(deps, p)
	if err != nil {
		return err
	}
	var errs []error
	for _, t := range targets {
		l := deps[t]
		if err := b.vx.brokenUnder(t, l.Deps); err != nil {
			return err
		}
		files := map[string]bool{}
		names := vetGoFiles(l)
		if plain(t) == p.ImportPath {
			names = slices.Concat(names, abs(p.Dir, ignoredGo(p)))
		}
		for _, f := range names {
			files[f] = true
		}
		out, err := b.vx.outputOf(files, b.vetRules(l))
		if err != nil {
			return err
		}
		if out != "" {
			errs = append(errs, &VetError{Package: t, Output: out})
		}
	}
	return errors.Join(errs...)
}

func (b *Batch) vxlintWhile(ctx context.Context, p Package, build func() error) error {
	vetErr := make(chan error, 1)
	recovery.Go(ctx, func() {
		err := errors.New("vet panicked")
		defer func() { vetErr <- err }()
		err = b.vxlintVet(p)
	})
	buildErr := build()
	if err := <-vetErr; err != nil {
		return err
	}
	return buildErr
}
