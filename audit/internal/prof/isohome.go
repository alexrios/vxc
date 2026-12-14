package prof

import (
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"github.com/versatile-sh/vxc/audit/internal/hostenv"
)

var relocatedVars = []string{"XDG_CACHE_HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_RUNTIME_DIR"}

var toolchainVars = []string{"GOCACHE", "GOPATH", "GOMODCACHE"}

var toolchainEnv = sync.OnceValue(func() []string {
	args := append([]string{"env"}, toolchainVars...)
	out, err := exec.Command("go", args...).Output()
	if err != nil {
		return nil
	}
	values := strings.Split(strings.TrimRight(string(out), "\n"), "\n")
	if len(values) != len(toolchainVars) {
		return nil
	}
	var env []string
	for i, name := range toolchainVars {
		if values[i] != "" {
			env = append(env, name+"="+values[i])
		}
	}
	return env
})

func envValue(env []string, name string) string {
	for i := len(env) - 1; i >= 0; i-- {
		if v, ok := strings.CutPrefix(env[i], name+"="); ok {
			return v
		}
	}
	return ""
}

func uniqueDir(parent string, width int) string {
	width = max(width, 1)
	for {
		var name strings.Builder
		for name.Len() < width {
			fmt.Fprintf(&name, "%x", rand.Uint64())
		}
		dir := filepath.Join(parent, name.String()[:width])
		if os.Mkdir(dir, 0o700) == nil {
			return dir
		}
	}
}

func freshHome(ctx context.Context) ([]string, func()) {
	parent := hostenv.From(ctx).List()
	realHome := envValue(parent, "HOME")
	base := os.TempDir()
	home := uniqueDir(base, len(realHome)-len(base)-1)
	env := []string{"HOME=" + home}
	for _, v := range relocatedVars {
		value := envValue(parent, v)
		if value == "" {
			continue
		}
		var dir string
		if rel, ok := strings.CutPrefix(value, realHome); ok && realHome != "" {
			dir = home + rel
			_ = os.MkdirAll(dir, 0o700)
		} else {
			dir = uniqueDir(home, len(value)-len(home)-1)
		}
		env = append(env, v+"="+dir)
	}
	env = append(env, toolchainEnv()...)
	return env, func() { _ = os.RemoveAll(home) }
}

func exactSpec(ctx context.Context, o Options, bin, dir, run string) (RunSpec, func()) {
	home, cleanup := freshHome(ctx)
	return RunSpec{Binary: bin, Dir: dir, OutputDir: absRoot(o.Root), Run: run, Count: 1, Timeout: o.Timeout, Verbose: o.AllocFast, Native: allocExactOn(o), CPUs: cpusFor(ctx, false), Env: append(exactEnv(ctx), home...)}, cleanup
}

func absRoot(root string) string {
	if root == "" {
		return ""
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return root
	}
	return abs
}
