package build

import (
	"context"
	"fmt"
	gobuild "go/build"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
)

type cgoUnit struct {
	pkg, name, dir, obj string
	cgoFiles, cFiles    []string
	cppflags, cflags    []string
	ldflags, syso       []string
}

var (
	cgoCompileFlag = sync.OnceValue(func() *regexp.Regexp {
		return regexp.MustCompile(`^-(D[A-Za-z_][A-Za-z0-9_]*(=[A-Za-z0-9_.]*)?|U[A-Za-z_][A-Za-z0-9_]*|I[A-Za-z0-9_./][^@,]*|O[0-3sz]?|g[0-3]?|std=(c|gnu)(89|99|11|17|18|2x|23)|W(no-)?(all|extra|error|unused-parameter|unused-variable|unused-function|deprecated-declarations|pedantic)|pthread|fPIC|fpic|m(32|64)|march=[a-z0-9][a-z0-9.-]*)$`)
	})
	cgoLinkFlag = sync.OnceValue(func() *regexp.Regexp {
		return regexp.MustCompile(`^-(L[A-Za-z0-9_./][^@,]*|l[A-Za-z0-9_][A-Za-z0-9_.+-]*|pthread)$`)
	})
	cgoEnvLinkFlag = sync.OnceValue(func() *regexp.Regexp {
		return regexp.MustCompile(`^-(L[A-Za-z0-9_./][^@,]*|l[A-Za-z0-9_][A-Za-z0-9_.+-]*|pthread|O[0-3sz]?|g[0-3]?)$`)
	})
	cgoSplitFlag = map[string]bool{"-I": true, "-D": true, "-U": true, "-L": true, "-l": true}
	cgoEnvKeys   = []string{"GOGCCFLAGS", "CGO_CPPFLAGS", "CGO_CFLAGS", "CGO_LDFLAGS"}
)

func cgoFlagsOK(flags []string, re *regexp.Regexp) bool {
	for i := 0; i < len(flags); i++ {
		f := flags[i]
		if cgoSplitFlag[f] && i+1 < len(flags) && flags[i+1] != "" && !strings.ContainsAny(flags[i+1][:1], "-@") {
			f += flags[i+1]
			i++
		}
		if !re.MatchString(f) || strings.HasPrefix(f, "-lto_library") {
			return false
		}
	}
	return true
}

func cgoPolicySet(environ []string) bool {
	return slices.ContainsFunc(environ, func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		return strings.HasPrefix(name, "CGO_") && (strings.HasSuffix(name, "_ALLOW") || strings.HasSuffix(name, "_DISALLOW"))
	})
}

func envFlags(s string) ([]string, error) {
	if strings.ContainsAny(s, `"'`) {
		return nil, fmt.Errorf("%w: quoted cgo flags", ErrUnsupported)
	}
	return strings.Fields(s), nil
}

func buildContext(env map[string]string, tags []string) gobuild.Context {
	ctxt := gobuild.Default
	ctxt.GOOS, ctxt.GOARCH, ctxt.CgoEnabled, ctxt.BuildTags = env["GOOS"], env["GOARCH"], env["CGO_ENABLED"] == "1", tags
	return ctxt
}

func scanDir(p Package, env map[string]string, tags []string) (*gobuild.Package, error) {
	ctxt := buildContext(env, tags)
	bp, err := ctxt.ImportDir(p.Dir, 0)
	if err != nil {
		return nil, fmt.Errorf("%w: cgo scan of %s: %w", ErrUnsupported, p.ImportPath, err)
	}
	return bp, nil
}

func planCgo(p Package, bp *gobuild.Package, env map[string]string, environ []string, obj string) (cgoUnit, error) {
	if cgoPolicySet(environ) {
		return cgoUnit{}, fmt.Errorf("%w: CGO_*_ALLOW or CGO_*_DISALLOW is set", ErrUnsupported)
	}
	var err error
	switch {
	case len(bp.CXXFiles)+len(bp.MFiles)+len(bp.FFiles)+len(bp.SwigFiles)+len(bp.SwigCXXFiles) > 0:
		return cgoUnit{}, fmt.Errorf("%w: cgo with C++, Objective-C, Fortran or SWIG", ErrUnsupported)
	case len(bp.SFiles) > 0:
		return cgoUnit{}, fmt.Errorf("%w: cgo with assembly", ErrUnsupported)
	case len(bp.CgoPkgConfig) > 0:
		return cgoUnit{}, fmt.Errorf("%w: cgo pkg-config", ErrUnsupported)
	case !slices.Equal(bp.CgoFiles, p.CgoFiles):
		return cgoUnit{}, fmt.Errorf("%w: cgo files differ from go list", ErrUnsupported)
	}
	u := cgoUnit{pkg: p.ImportPath, name: bp.Name, dir: p.Dir, obj: obj + string(filepath.Separator), cgoFiles: bp.CgoFiles, cFiles: bp.CFiles, syso: p.SysoFiles}
	var envCPP, envC, envLD []string
	if envCPP, err = envFlags(env["CGO_CPPFLAGS"]); err != nil {
		return cgoUnit{}, err
	}
	if envC, err = envFlags(env["CGO_CFLAGS"]); err != nil {
		return cgoUnit{}, err
	}
	if envLD, err = envFlags(env["CGO_LDFLAGS"]); err != nil {
		return cgoUnit{}, err
	}
	u.cppflags = slices.Concat(envCPP, bp.CgoCPPFLAGS, []string{"-I", u.obj})
	u.cflags = slices.Concat(envC, bp.CgoCFLAGS)
	u.ldflags = slices.Concat(envLD, bp.CgoLDFLAGS)
	if !cgoFlagsOK(slices.Concat(envCPP, bp.CgoCPPFLAGS, u.cflags), cgoCompileFlag()) || !cgoFlagsOK(envLD, cgoEnvLinkFlag()) || !cgoFlagsOK(bp.CgoLDFLAGS, cgoLinkFlag()) {
		return cgoUnit{}, fmt.Errorf("%w: cgo flags outside the native allow-list", ErrUnsupported)
	}
	return u, nil
}

func (u cgoUnit) goFiles() []string {
	out := []string{u.obj + "_cgo_gotypes.go"}
	for _, f := range u.cgoFiles {
		out = append(out, u.obj+strings.TrimSuffix(f, ".go")+".cgo1.go")
	}
	return out
}

func (c compiler) ccBase(u cgoUnit, env map[string]string) (base []string, prefixMap string, err error) {
	cc, err := envFlags(env["CC"])
	if err != nil || len(cc) != 1 {
		return nil, "", fmt.Errorf("%w: C compiler %q", ErrUnsupported, env["CC"])
	}
	flags, err := envFlags(env["GOGCCFLAGS"])
	if err != nil {
		return nil, "", err
	}
	for _, f := range flags {
		if name, _, ok := strings.Cut(f, "="); ok && (name == "-ffile-prefix-map" || name == "-fdebug-prefix-map") {
			prefixMap = name
		}
	}
	flags = slices.DeleteFunc(flags, func(f string) bool {
		return strings.HasPrefix(f, "-ffile-prefix-map=") || strings.HasPrefix(f, "-fdebug-prefix-map=")
	})
	return slices.Concat(cc, []string{"-I", u.dir}, flags), prefixMap, nil
}

func (c compiler) cgoEnv(env map[string]string, extra ...string) []string {
	return slices.Concat(c.env, []string{"TERM=dumb", "CC=" + env["CC"], "GOOS=" + env["GOOS"], "GOARCH=" + env["GOARCH"]}, extra)
}

func (c compiler) runCgo(ctx context.Context, u cgoUnit, env map[string]string) (goFiles, objects []string, err error) {
	if err := os.MkdirAll(u.obj, 0o750); err != nil {
		return nil, nil, err
	}
	args := []string{"-objdir", u.obj, "-importpath", u.pkg}
	var extra []string
	if len(u.ldflags) > 0 {
		quoted := make([]string, len(u.ldflags))
		for i, f := range u.ldflags {
			quoted[i] = strconv.Quote(f)
		}
		args, extra = append(args, "-ldflags="+strings.Join(quoted, " ")), []string{"CGO_LDFLAGS="}
	}
	args = slices.Concat(args, []string{"--"}, u.cppflags, u.cflags, abs(u.dir, u.cgoFiles))
	if err := c.tool(ctx, u.dir, u.pkg, filepath.Join(c.tools, "cgo"), args, c.cgoEnv(env, extra...)); err != nil {
		return nil, nil, err
	}
	base, prefixMap, err := c.ccBase(u, env)
	if err != nil {
		return nil, nil, err
	}
	if prefixMap != "" {
		base = append(base, prefixMap+"="+strings.TrimSuffix(u.obj, string(filepath.Separator))+"=/tmp/go-build")
	}
	flags := slices.Concat(u.cppflags, u.cflags)
	sources := []string{u.obj + "_cgo_export.c"}
	for _, f := range u.cgoFiles {
		sources = append(sources, u.obj+strings.TrimSuffix(f, ".go")+".cgo2.c")
	}
	sources = append(sources, abs(u.dir, u.cFiles)...)
	objects = make([]string, len(sources))
	for i, src := range sources {
		objects[i] = fmt.Sprintf("%s_x%03d.o", u.obj, i+1)
		if err := c.cc(ctx, u, env, base, flags, src, objects[i]); err != nil {
			return nil, nil, err
		}
	}
	dynGo, dynObj, err := c.dynimport(ctx, u, env, base, flags, objects)
	if err != nil {
		return nil, nil, err
	}
	return append(u.goFiles(), dynGo...), append(objects, dynObj...), nil
}

func (c compiler) cc(ctx context.Context, u cgoUnit, env map[string]string, base, flags []string, src, out string) error {
	args := slices.Concat(base[1:], flags, []string{"-o", out, "-c", filepath.Base(src)})
	return c.tool(ctx, filepath.Dir(src), u.pkg, base[0], args, c.cgoEnv(env))
}

func (c compiler) dynimport(ctx context.Context, u cgoUnit, env map[string]string, base, flags, objects []string) (goFiles, objs []string, err error) {
	main := u.obj + "_cgo_main.o"
	if err := c.cc(ctx, u, env, base, flags, u.obj+"_cgo_main.c", main); err != nil {
		return nil, nil, err
	}
	dyn := u.obj + "_cgo_.o"
	ldflags := u.ldflags
	if env["GOARCH"] == "arm" && env["GOOS"] == "linux" || env["GOOS"] == "android" {
		if !slices.Contains(ldflags, "-no-pie") {
			ldflags = append(slices.Clone(ldflags), "-pie")
		}
		if slices.Contains(ldflags, "-pie") && slices.Contains(ldflags, "-static") {
			ldflags = slices.DeleteFunc(slices.Clone(ldflags), func(f string) bool { return f == "-static" })
		}
	}
	link := slices.Concat(base[1:], []string{"-o", dyn, main}, objects, abs(u.dir, u.syso), ldflags)
	if err := c.tool(ctx, u.dir, u.pkg, base[0], link, c.cgoEnv(env)); err != nil {
		fail := u.obj + "dynimportfail"
		return nil, []string{fail}, os.WriteFile(fail, nil, 0o600)
	}
	out := u.obj + "_cgo_import.go"
	args := []string{"-dynpackage", u.name, "-dynimport", dyn, "-dynout", out}
	return []string{out}, nil, c.tool(ctx, u.dir, u.pkg, filepath.Join(c.tools, "cgo"), args, c.cgoEnv(env))
}
