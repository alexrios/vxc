package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/vxc/kit/cache"
	"github.com/versatile-sh/vxc/test/cacheprog"
	"github.com/versatile-sh/vxc/test/recovery"
)

// StdBundleEnv turns the standard library bundle off ("off") or makes it report what it fetched ("verbose").
const StdBundleEnv = "VXTEST_STD_BUNDLE"

const (
	stdBundleWait    = 2 * time.Minute
	stdBundleMaxSize = 240 << 20
)

var stdKeyEnv = []string{"GOVERSION", "GOOS", "GOARCH", "GOAMD64", "GOARM", "GOARM64", "GO386", "GOPPC64", "GOMIPS", "GOMIPS64", "GORISCV64", "GOWASM",
	"GOEXPERIMENT", "GOFLAGS", "CGO_ENABLED", "CC", "CXX", "CGO_CFLAGS", "CGO_CPPFLAGS", "CGO_CXXFLAGS", "CGO_FFLAGS", "CGO_LDFLAGS"}

var flagsOutsideTheBuild = []string{"mod", "modfile", "modcacherw", "p", "count", "timeout", "run", "vet", "buildvcs", "x", "v", "n", "work", "short", "failfast", "json"}

type stdBundle struct {
	cancel context.CancelFunc
	done   chan struct{}
	note   string
	once   sync.Once
}

func startStdBundle(ctx context.Context, dir string, o options) *stdBundle {
	mode := getenv(ctx, StdBundleEnv)
	if o.dry || o.remote == "" || mode == "off" {
		return nil
	}
	ctx, cancel := context.WithCancel(ctx)
	b := &stdBundle{cancel: cancel, done: make(chan struct{})}
	go func() {
		defer recovery.Done(ctx, func() { close(b.done) })
		b.note = installStdBundle(ctx, dir, o, mode == "verbose")
	}()
	return b
}

func (b *stdBundle) wait(stderr io.Writer) {
	if b == nil {
		return
	}
	select {
	case <-b.done:
	case <-time.After(stdBundleWait):
		b.cancel()
		<-b.done
	}
	b.report(stderr)
}

func (b *stdBundle) stop(stderr io.Writer) {
	if b == nil {
		return
	}
	b.cancel()
	<-b.done
	b.report(stderr)
}

func (b *stdBundle) report(stderr io.Writer) {
	b.once.Do(func() {
		if b.note != "" {
			fmt.Fprintln(stderr, b.note)
		}
	})
}

func installStdBundle(ctx context.Context, dir string, o options, verbose bool) string {
	env, err := goEnvJSON(ctx, dir, environ(ctx))
	if err != nil {
		return "vxtest: std bundle: " + err.Error()
	}
	k := stdKey(env)
	local := cache.Dir(goCacheDir(o.cacheRoot()))
	marker := filepath.Join(string(local), ".std-bundle-"+k.String()[:16])
	if _, err := os.Stat(marker); err == nil {
		return ""
	}
	rs, err := cache.OpenRemote(o.remote, environ(ctx), cache.Context{Context: func() context.Context { return ctx }, Clock: time.Now})
	if err != nil {
		return "vxtest: std bundle: " + err.Error()
	}
	start := time.Now()
	raw, ok, err := rs.Get(k)
	switch {
	case err != nil:
		return "vxtest: std bundle: not fetched, building the standard library locally: " + err.Error()
	case !ok:
		if verbose {
			return fmt.Sprintf("vxtest: std bundle %s: none on the remote; seed one with vxtest cache seed-std", k.String()[:16])
		}
		return ""
	}
	if len(raw) > stdBundleMaxSize {
		return fmt.Sprintf("vxtest: std bundle: %d bytes, over the %d it accepts; building the standard library locally", len(raw), stdBundleMaxSize)
	}
	fetched := time.Since(start)
	st, err := cacheprog.Unpack(bytes.NewReader(raw), local)
	if err != nil {
		return "vxtest: std bundle: damaged, building the standard library locally: " + err.Error()
	}
	if err := os.MkdirAll(string(local), 0o750); err == nil {
		_ = os.WriteFile(marker, nil, 0o600)
	}
	if !verbose {
		return ""
	}
	return fmt.Sprintf("vxtest: std bundle %s: %d bytes fetched in %s, unpacked in %s (%s)", k.String()[:16], len(raw), fetched.Round(time.Millisecond), (time.Since(start) - fetched).Round(time.Millisecond), st)
}

func stdKey(env map[string]string) cache.Key {
	h := sha256.New()
	fmt.Fprintln(h, "vxtest std bundle v1")
	names := slices.Clone(stdKeyEnv)
	sort.Strings(names)
	for _, n := range names {
		v := env[n]
		if n == "GOFLAGS" {
			v = buildFlags(v)
		}
		fmt.Fprintf(h, "%s=%s\n", n, v)
	}
	var k cache.Key
	copy(k[:], h.Sum(nil))
	return k
}

func buildFlags(goflags string) string {
	var keep []string
	for _, f := range strings.Fields(goflags) {
		name, _, _ := strings.Cut(strings.TrimLeft(f, "-"), "=")
		if !slices.Contains(flagsOutsideTheBuild, name) && !slices.Contains(keep, f) {
			keep = append(keep, f)
		}
	}
	return strings.Join(keep, " ")
}

func goEnvJSON(ctx context.Context, dir string, environ []string) (map[string]string, error) {
	cmd := environment{vars: environ, scoped: true}.command(ctx, dir, "go", append([]string{"env", "-json"}, stdKeyEnv...)...)
	raw, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go env: %w", err)
	}
	env := map[string]string{}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, fmt.Errorf("go env: %w", err)
	}
	return env, nil
}

// CacheCmd runs vxtest cache, whose one subcommand, seed-std, builds the standard library and uploads it as the bundle
// the same machine settings read; it returns the exit code.
func CacheCmd(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "clean" {
		return cleanSharedCaches(ctx, stdout, stderr)
	}
	if len(args) == 0 || args[0] != "seed-std" {
		fmt.Fprintln(stderr, "usage: vxtest cache seed-std [-remote url] | vxtest cache clean")
		return 2
	}
	fs := flag.NewFlagSet("vxtest cache seed-std", flag.ContinueOnError)
	fs.SetOutput(stderr)
	remote := fs.String("remote", getenv(ctx, "VXTEST_REMOTE"), "remote cache that receives the bundle: http(s)://host/path or s3://bucket/prefix")
	if err := fs.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if *remote == "" {
		fmt.Fprintln(stderr, "vxtest cache seed-std: no remote: pass -remote or set VXTEST_REMOTE")
		return 2
	}
	if err := seedStd(ctx, *remote, stdout); err != nil {
		fmt.Fprintln(stderr, "vxtest cache seed-std:", err)
		return 1
	}
	return 0
}

func seedStd(ctx context.Context, remote string, stdout io.Writer) error {
	rs, err := cache.OpenRemote(remote, environ(ctx), cache.Context{Context: func() context.Context { return ctx }, Clock: time.Now})
	if err != nil {
		return err
	}
	if _, readOnly := rs.(cache.ReadOnly); readOnly {
		return fmt.Errorf("%s is set: the remote would never be written", cache.ReadOnlyEnv)
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(envFrom(ctx).tempDir(), "vxtest-std-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	seed := filepath.Join(tmp, "stub")
	progDir := filepath.Join(tmp, "go")
	environ := append(environ(ctx), "GOTOOLCHAIN=local", "GOWORK=off", "GOCACHE="+filepath.Join(tmp, "gocache"), "VXTEST_REMOTE=", "GOCACHEPROG="+exe+" cacheprog -dir "+progDir)
	if err := os.MkdirAll(seed, 0o750); err != nil {
		return err
	}
	env, err := goEnvJSON(ctx, seed, environ)
	if err != nil {
		return err
	}
	environ = append(environ, "GOFLAGS="+buildFlags(env["GOFLAGS"]))
	env["GOFLAGS"] = buildFlags(env["GOFLAGS"])
	list, err := goOutput(ctx, seed, environ, "list", "std")
	if err != nil {
		return err
	}
	var src strings.Builder
	src.WriteString("package stdseed\n\nimport (\n")
	for _, p := range strings.Fields(list) {
		if importableStd(p) {
			fmt.Fprintf(&src, "\t_ %q\n", p)
		}
	}
	src.WriteString(")\n")
	files := map[string]string{"go.mod": "module stdseed\n" + goDirective(env["GOVERSION"]), "seed.go": src.String(), "seed_test.go": "package stdseed\n"}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(seed, name), []byte(body), 0o600); err != nil {
			return err
		}
	}
	start := time.Now()
	if out, err := goOutput(ctx, seed, environ, "test", "-run", "^$", "-count=1", "./..."); err != nil {
		return fmt.Errorf("building the standard library: %w\n%s", err, out)
	}
	built := time.Since(start)
	var buf bytes.Buffer
	n, err := cacheprog.Pack(cache.Dir(progDir), &buf)
	if err != nil {
		return err
	}
	if buf.Len() > stdBundleMaxSize {
		return fmt.Errorf("the bundle is %d bytes, over the %d the remote accepts", buf.Len(), stdBundleMaxSize)
	}
	k := stdKey(env)
	if err := rs.Put(k, buf.Bytes()); err != nil {
		return fmt.Errorf("uploading the bundle: %w", err)
	}
	fmt.Fprintf(stdout, "std bundle %s: %s %s/%s, %d entries, %d bytes, built in %s\n", k.String()[:16], env["GOVERSION"], env["GOOS"], env["GOARCH"], n, buf.Len(), built.Round(time.Millisecond))
	return nil
}

func goOutput(ctx context.Context, dir string, environ []string, args ...string) (string, error) {
	cmd := environment{vars: environ, scoped: true}.command(ctx, dir, "go", args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return stderr.String(), err
	}
	return string(out), nil
}

func goDirective(version string) string {
	v := strings.TrimPrefix(version, "go")
	parts := strings.SplitN(v, ".", 3)
	if len(parts) < 2 || strings.ContainsAny(v, " +-") {
		return ""
	}
	return "go " + parts[0] + "." + parts[1] + "\n"
}

func importableStd(p string) bool {
	if p == "unsafe" || p == "C" || strings.HasPrefix(p, "cmd/") || strings.HasPrefix(p, "vendor/") {
		return false
	}
	return !slices.Contains(strings.Split(p, "/"), "internal")
}

func cleanSharedCaches(ctx context.Context, stdout, stderr io.Writer) int {
	dir, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(stderr, "vxtest cache clean:", err)
		return 2
	}
	out, err := goOutput(ctx, dir, environ(ctx), "env", "GOCACHE")
	goCache := strings.TrimSpace(out)
	if err != nil || goCache == "" || goCache == "off" {
		fmt.Fprintln(stderr, "vxtest cache clean: no go build cache to clean")
		return 1
	}
	shared := filepath.Join(goCache, "vxtest")
	if err := os.RemoveAll(shared); err != nil {
		fmt.Fprintln(stderr, "vxtest cache clean:", err)
		return 1
	}
	fmt.Fprintln(stdout, "removed", shared)
	return 0
}
