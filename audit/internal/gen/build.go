package gen

import (
	"context"
	"fmt"
	"github.com/versatile-sh/vxc/audit/internal/hostenv"
	"github.com/versatile-sh/vxc/audit/internal/procgroup"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/engine"
	"github.com/versatile-sh/vxc/audit/internal/golist"
)

type cmdResult struct {
	Out      []byte
	Failed   bool
	TimedOut bool
}

func runCmd(ctx context.Context, dir string, env []string, timeout time.Duration, name string, args ...string) (cmdResult, error) {
	rctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(rctx, name, args...)
	cmd.Dir = dir
	cmd.Env = append(hostenv.From(ctx).List(), env...)
	procgroup.Isolate(cmd)
	out, err := cmd.CombinedOutput()
	res := cmdResult{Out: out}
	if err == nil {
		return res, nil
	}
	switch {
	case ctx.Err() != nil:
		return res, ctx.Err()
	case rctx.Err() != nil:
		res.TimedOut = true
	default:
		if _, ok := err.(*exec.ExitError); !ok {
			return res, fmt.Errorf("%s: %w", name, err)
		}
		res.Failed = true
	}
	return res, nil
}

// BuildError is a package that does not compile, with the first compiler line.
type BuildError struct{ Reason string }

// Error returns the reason the build failed.
func (e *BuildError) Error() string { return e.Reason }

type schemata struct {
	pkg     golist.Package
	tmp     string
	tags    string
	extra   map[string][]byte
	targets []Target
}

func (s schemata) build(ctx context.Context) (string, error) {
	replace, err := s.replacements()
	if err != nil {
		return "", err
	}
	overlay, err := engine.WriteOverlay(filepath.Join(s.tmp, "overlay.json"), replace)
	if err != nil {
		return "", err
	}
	binary := filepath.Join(s.tmp, "mut", engine.TestBinaryName(s.pkg.ImportPath))
	args := []string{"test", "-c", "-vet=off"}
	if s.tags != "" {
		args = append(args, "-tags", s.tags)
	}
	args = append(args, "-overlay", overlay, "-o", binary)
	res, err := runCmd(ctx, s.pkg.Dir, nil, 10*time.Minute, "go", args...)
	if err != nil {
		return "", fmt.Errorf("go test -c: %w", err)
	}
	if res.Failed || res.TimedOut {
		return "", &BuildError{Reason: engine.FirstErrorLine(res.Out)}
	}
	return binary, nil
}

func (s schemata) replacements() (map[string]string, error) {
	srcs := map[string][]byte{}
	for _, name := range s.pkg.GoFiles {
		src, err := os.ReadFile(filepath.Join(s.pkg.Dir, name))
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", name, err)
		}
		srcs[name] = src
	}
	typed, err := engine.TypeCheck(s.pkg.Name, srcs)
	if err != nil {
		return nil, err
	}
	replace := map[string]string{}
	for name, group := range byFile(s.targets) {
		out, err := rewriteFile(typed, name, srcs[name], group)
		if err != nil {
			return nil, err
		}
		dst := filepath.Join(s.tmp, "src", name)
		if err := engine.WriteFile(dst, out); err != nil {
			return nil, err
		}
		replace[filepath.Join(s.pkg.Dir, name)] = dst
	}
	if err := s.addFiles(replace); err != nil {
		return nil, err
	}
	return replace, nil
}

func (s schemata) addFiles(replace map[string]string) error {
	files := map[string][]byte{engine.MutantFileName: engine.MutantFileSource(s.pkg.Name)}
	for name, data := range s.extra {
		files[name] = data
	}
	for name, data := range files {
		dst := filepath.Join(s.tmp, "extra", name)
		if err := engine.WriteFile(dst, data); err != nil {
			return err
		}
		replace[filepath.Join(s.pkg.Dir, name)] = dst
	}
	return nil
}

func byFile(targets []Target) map[string][]Target {
	out := map[string][]Target{}
	for _, t := range targets {
		out[t.File] = append(out[t.File], t)
	}
	return out
}
