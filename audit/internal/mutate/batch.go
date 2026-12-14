package mutate

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/engine"
)

func (m *modRun) batchBuild(ctx context.Context, testers []*pkgRun) map[int]buildOutcome {
	if m.opts.EachBuild || m.opts.nativeBuilder() || m.opts.budgeted() {
		return nil
	}
	names := map[string]int{}
	for _, p := range testers {
		names[engine.TestBinaryName(p.pkg.ImportPath)]++
	}
	var members []int
	for i, p := range testers {
		if names[engine.TestBinaryName(p.pkg.ImportPath)] == 1 {
			members = append(members, i)
		}
	}
	if len(members) < 2 {
		return nil
	}
	mutDir, coverDir := filepath.Join(m.dir, "batch-mut"), filepath.Join(m.dir, "batch-cover")
	paths := make([]string, len(members))
	for k, i := range members {
		paths[k] = testers[i].pkg.ImportPath
	}
	env := childEnv(m.opts.Env)
	dir := testers[members[0]].pkg.Dir
	var mutOK, covOK bool
	var mutWall, covWall time.Duration
	var wg sync.WaitGroup
	wg.Go(func() {
		mutWall, mutOK = goTestBuildBatch(ctx, dir, env, mutDir, paths, m.buildArgs()...)
	})
	covOK = true
	if m.opts.Selection == "cover" && !m.opts.OneBuild {
		wg.Go(func() {
			covWall, covOK = goTestBuildBatch(ctx, dir, env, coverDir, paths, m.opts.tagArgs("-cover", "-covermode=set", "-coverpkg="+m.coverpkg)...)
		})
	}
	wg.Wait()
	if !mutOK || !covOK {
		return nil
	}
	done := map[int]buildOutcome{}
	for _, i := range members {
		p := testers[i]
		if !p.adoptBatch(mutDir, coverDir) {
			continue
		}
		p.result.Builds = 1
		p.result.BuildMS = ms(mutWall) / int64(len(members))
		if m.opts.Selection == "cover" && !m.opts.OneBuild {
			p.result.Builds = 2
			p.result.BuildMS += ms(covWall) / int64(len(members))
		}
		done[i] = buildOutcome{}
	}
	return done
}

func (p *pkgRun) adoptBatch(mutDir, coverDir string) bool {
	name := engine.TestBinaryName(p.pkg.ImportPath)
	p.mutBinary = filepath.Join(p.tmp, "mut", name)
	moves := map[string]string{filepath.Join(mutDir, name): p.mutBinary}
	if p.opts.Selection == "cover" && !p.opts.OneBuild {
		moves[filepath.Join(coverDir, name)] = p.coverBinary()
	}
	for from, to := range moves {
		if os.MkdirAll(filepath.Dir(to), 0o755) != nil || os.Rename(from, to) != nil {
			return false
		}
	}
	return true
}

func goTestBuildBatch(ctx context.Context, dir string, env []string, out string, paths []string, extra ...string) (time.Duration, bool) {
	if err := os.MkdirAll(out, 0o755); err != nil {
		return 0, false
	}
	args := append([]string{"test", "-c", "-vet=off"}, extra...)
	args = append(append(args, "-o", out+string(filepath.Separator)), paths...)
	res := runCommand(ctx, dir, env, 0, "go", args...)
	return res.Wall, res.Err == nil && !res.Failed
}
