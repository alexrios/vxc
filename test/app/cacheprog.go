package app

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/versatile-sh/vxc/kit/cache"
	"github.com/versatile-sh/vxc/test/cacheprog"
)

// CacheProg runs vxtest cacheprog, the GOCACHEPROG server, on stdin and stdout; it returns the exit code.
func CacheProg(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("vxtest cacheprog", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", goCacheDir(defaultCache(environment{})), "local directory of the build outputs")
	remote := fs.String("remote", os.Getenv("VXTEST_REMOTE"), "remote cache: http(s)://host/path or s3://bucket/prefix")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	srv := &cacheprog.Server{Local: cache.Dir(*dir), Now: time.Now}
	if *remote != "" {
		rs, err := cache.OpenRemote(*remote, os.Environ(), remoteContext)
		if err != nil {
			fmt.Fprintln(stderr, "vxtest cacheprog:", err)
			return 2
		}
		srv.Remote = cache.NewTolerant(rs)
	}
	if err := srv.Serve(stdin, stdout); err != nil {
		fmt.Fprintln(stderr, "vxtest cacheprog:", err)
		return 1
	}
	return 0
}

var remoteContext = cache.Context{Context: context.Background, Clock: time.Now}

func goCacheDir(resultCache string) string {
	if resultCache == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(resultCache), "go")
}

func (o options) cacheProgEnv() []string {
	if o.remote == "" {
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return nil
	}
	o.std.wait(os.Stderr)
	return []string{"GOCACHEPROG=" + exe + " cacheprog -dir " + goCacheDir(o.cacheRoot()) + " -remote " + o.remote}
}

func (o options) testEnv(workers int) []string {
	return append(o.res.env(workers), o.cacheProgEnv()...)
}

func (o options) cacheRoot() string {
	if o.cache != "" {
		return o.cache
	}
	return defaultCache(o.env)
}

func (o options) resultStore() cache.Store {
	local := cache.Dir(o.cache)
	if o.remote == "" {
		return local
	}
	rs, err := cache.OpenRemote(o.remote, o.env.list(), remoteContext)
	if err != nil {
		return local
	}
	return cache.Layered{Fast: local, Slow: cache.NewTolerant(rs)}
}

func (o options) binaries(goCache string) binaries {
	if o.cache == "" {
		return ""
	}
	o.goCache = goCache
	return binaries(o.sharedCache("VXTEST_BINARY_CACHE", "bin"))
}
