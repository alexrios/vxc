package app

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/versatile-sh/vxc/kit/load"
	"github.com/versatile-sh/vxc/test/recovery"
)

type specBuild struct {
	mu     sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}
	bins   string
	dst    string
	args   []string
	stderr string
	err    error
}

func testBuildArgs(graph []string, rf goFlags, ldflags []string, vetOff bool) []string {
	var skipVet []string
	if vetOff {
		skipVet = []string{"-vet=off"}
	}
	return slices.Concat(graph, rf.build(), skipVet, rf.coverBuild(), ldflags)
}

func (s *specBuild) start(ctx context.Context, dir string, o options, env map[string]string) {
	if s == nil || o.vetEngine == "vxlint" || o.build != "go" || !o.all || o.dry || o.remote != "" || o.cache == "" || compileOnly(o.goFlags) || len(o.actionGraph().flag) > 0 {
		return
	}
	rf := flagsFrom(env, o.goFlags)
	if !rf.fresh || !rf.cacheable || rf.cover.on || rf.extra.fuzz != "" || len(rf.extra.profiles) > 0 {
		return
	}
	kept := o.binaries(env["GOCACHE"])
	if left, err := os.ReadDir(string(kept)); kept == "" || (err == nil && len(left) > 0) {
		return
	}
	bins, err := kept.scratch(o.env)
	if err != nil {
		return
	}
	ctx, cancel := context.WithCancel(ctx)
	s.mu.Lock()
	s.cancel, s.done, s.bins = cancel, make(chan struct{}), bins
	s.dst = filepath.Join(bins, "spec")
	s.args = testBuildArgs(nil, rf, stripped(env["GOFLAGS"]), false)
	done, dst, args := s.done, s.dst, s.args
	s.mu.Unlock()
	if os.MkdirAll(dst, 0o750) != nil {
		cancel()
		close(done)
		return
	}
	go func() {
		defer recovery.Done(ctx, func() { close(done) })
		var stderr bytes.Buffer
		cmd := command(ctx, dir, "go", slices.Concat([]string{"test", "-c", "-o", dst + string(filepath.Separator)}, args, o.patterns)...)
		cmd.Stderr, cmd.Env = &stderr, cmd.Environ()
		err := runGoBuild(cmd)
		s.mu.Lock()
		s.stderr, s.err = strings.TrimSpace(stderr.String()), err
		s.mu.Unlock()
	}()
}

func (s *specBuild) claim(universe, missed, link []*load.Package, rf goFlags, ldflags []string, vetOn bool) *specBuild {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	started := s.done != nil
	args := s.args
	s.mu.Unlock()
	if !started {
		return nil
	}
	tested := 0
	for _, p := range universe {
		if len(p.TestGoFiles)+len(p.XTestGoFiles) > 0 {
			tested++
		}
	}
	if vetOn || len(link) != len(missed) || len(missed) != tested || len(batches(link)) != 1 || !slices.Equal(args, testBuildArgs(nil, rf, ldflags, false)) {
		s.drop()
		return nil
	}
	return s
}

func (s *specBuild) target(dst string) string {
	if s == nil {
		return dst
	}
	return s.dst
}

func (s *specBuild) build(compile func() (string, error)) (string, error) {
	if s == nil {
		return compile()
	}
	return s.wait()
}

func (s *specBuild) wait() (string, error) {
	<-s.done
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stderr, s.err
}

func (s *specBuild) drop() {
	if s == nil {
		return
	}
	s.mu.Lock()
	cancel, done := s.cancel, s.done
	s.mu.Unlock()
	if cancel == nil {
		return
	}
	cancel()
	<-done
}

func (s *specBuild) release() {
	if s == nil {
		return
	}
	s.drop()
	s.mu.Lock()
	bins := s.bins
	s.mu.Unlock()
	if bins != "" {
		_ = os.RemoveAll(bins)
	}
}
