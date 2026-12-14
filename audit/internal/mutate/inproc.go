package mutate

import (
	"context"
	"regexp"
	"runtime"
	"strconv"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/engine"
)

const minParallelismWall = 200 * time.Millisecond

var resultLine = regexp.MustCompile(`(?m)^--- (?:PASS|FAIL|SKIP): (\S+) \((\d+(?:\.\d+)?)s\)`)

func (p *pkgRun) measureInProcess(ctx context.Context) error {
	if len(p.infos) == 0 {
		return nil
	}
	res := runBinary(ctx, p.pkg.Dir, childEnv(p.opts.Env, engine.MutantEnv+"=0"), baselineTimeout, p.mutBinary, "-test.v", "-test.count=1")
	if res.Err != nil {
		return res.Err
	}
	if res.TimedOut {
		return nil
	}
	elapsed := parseElapsed(res.Out)
	var sum time.Duration
	for i := range p.infos {
		p.infos[i].Proc = elapsed[p.infos[i].Name]
		sum += p.infos[i].Proc
	}
	p.overhead = max(res.Wall-sum, 0)
	p.baseRSS = res.RSS
	if res.Wall >= minParallelismWall && res.CPU > 0 {
		p.parallelism = float64(res.CPU) / float64(res.Wall)
	}
	return nil
}

func parseElapsed(out []byte) map[string]time.Duration {
	elapsed := map[string]time.Duration{}
	for _, m := range resultLine.FindAllSubmatch(out, -1) {
		secs, err := strconv.ParseFloat(string(m[2]), 64)
		if err == nil {
			elapsed[string(m[1])] = time.Duration(secs * float64(time.Second))
		}
	}
	return elapsed
}

var cpuCount = runtime.NumCPU

func (p *pkgRun) tuneJobs() {
	if p.opts.JobsAuto {
		fit := int(float64(cpuCount()) / max(p.parallelism, 1))
		p.opts.Jobs = max(1, min(p.opts.Jobs, fit))
	}
	p.result.Jobs = p.opts.Jobs
}
