package build

import (
	"bufio"
	"context"
	"fmt"
	gobuild "go/build"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type asmUnit struct {
	pkg, dir, obj               string
	sfiles, syso, tags, objects []string
	std                         bool
}

func (u asmUnit) complete() bool { return len(u.sfiles)+len(u.syso)+len(u.objects) == 0 }

func (u asmUnit) hdr() string { return filepath.Join(u.obj, "go_asm.h") }

func (c compiler) asmArgs(u asmUnit, env map[string]string) []string {
	goos, goarch := env["GOOS"], env["GOARCH"]
	args := []string{"-p", u.pkg, "-trimpath", c.trimpath(u.pkg, u.obj), "-I", u.obj, "-I", filepath.Join(env["GOROOT"], "pkg", "include"), "-D", "GOOS_" + goos, "-D", "GOARCH_" + goarch}
	if u.std {
		args = append(args, "-std")
	}
	return slices.Concat(args, c.user.asm, archDefines(goarch, env))
}

func archDefines(goarch string, env map[string]string) []string {
	switch goarch {
	case "386":
		return []string{"-D", "GO386_" + env["GO386"]}
	case "amd64":
		return []string{"-D", "GOAMD64_" + env["GOAMD64"]}
	case "mips", "mipsle":
		return []string{"-D", "GOMIPS_" + env["GOMIPS"]}
	case "mips64", "mips64le":
		return []string{"-D", "GOMIPS64_" + env["GOMIPS64"]}
	case "ppc64", "ppc64le":
		return levels("GOPPC64_", []string{"power10", "power9", "power8"}, env["GOPPC64"])
	case "riscv64":
		return []string{"-D", "GORISCV64_" + env["GORISCV64"]}
	case "arm":
		level := "5"
		for _, l := range []string{"7", "6"} {
			if strings.Contains(env["GOARM"], l) {
				level = l
				break
			}
		}
		return levels("GOARM_", []string{"7", "6", "5"}, level)
	case "arm64":
		if lse(env["GOARM64"]) {
			return []string{"-D", "GOARM64_LSE"}
		}
	}
	return nil
}

func levels(prefix string, ladder []string, at string) []string {
	i := slices.Index(ladder, at)
	if i < 0 {
		i = len(ladder) - 1
	}
	var out []string
	for _, l := range ladder[i:] {
		out = append(out, "-D", prefix+l)
	}
	return out
}

func lse(goarm64 string) bool {
	version, opts, _ := strings.Cut(goarm64, ",")
	if slices.Contains(strings.Split(opts, ","), "lse") {
		return true
	}
	major, minor, ok := strings.Cut(strings.TrimPrefix(version, "v"), ".")
	return ok && (major == "9" || major == "8" && minor != "0")
}

func (c compiler) prepareAsm(ctx context.Context, u asmUnit, env map[string]string) ([]string, error) {
	if len(u.sfiles) == 0 {
		return nil, nil
	}
	if err := os.MkdirAll(u.obj, 0o750); err != nil {
		return nil, err
	}
	if err := os.WriteFile(u.hdr(), nil, 0o600); err != nil {
		return nil, err
	}
	symabis := filepath.Join(u.obj, "symabis")
	args := slices.Concat(c.asmArgs(u, env), []string{"-gensymabis", "-o", symabis}, abs(u.dir, u.sfiles))
	if err := c.runIn(ctx, u.dir, u.pkg, "asm", args); err != nil {
		return nil, err
	}
	return []string{"-symabis", symabis, "-asmhdr", u.hdr()}, nil
}

func (c compiler) finishAsm(ctx context.Context, u asmUnit, env map[string]string, archive string) error {
	if len(u.sfiles) > 0 {
		if err := copyHeaders(u, env); err != nil {
			return err
		}
	}
	var objects []string
	for _, s := range u.sfiles {
		o := filepath.Join(u.obj, strings.TrimSuffix(s, ".s")+".o")
		args := slices.Concat(c.asmArgs(u, env), []string{"-o", o, filepath.Join(u.dir, s)})
		if err := c.runIn(ctx, u.dir, u.pkg, "asm", args); err != nil {
			return err
		}
		objects = append(objects, o)
	}
	objects = slices.Concat(objects, u.objects, abs(u.dir, u.syso))
	if len(objects) == 0 {
		return nil
	}
	return appendMembers(archive, objects)
}

func copyHeaders(u asmUnit, env map[string]string) error {
	goos, goarch := env["GOOS"], env["GOARCH"]
	ctxt := gobuild.Default
	ctxt.GOOS, ctxt.GOARCH, ctxt.CgoEnabled, ctxt.BuildTags = goos, goarch, env["CGO_ENABLED"] == "1", u.tags
	entries, err := os.ReadDir(u.dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		name, ok := strings.CutSuffix(e.Name(), ".h")
		if !ok || e.IsDir() {
			continue
		}
		if match, err := ctxt.MatchFile(u.dir, e.Name()); err != nil || !match {
			continue
		}
		for _, r := range [][2]string{{"_" + goos + "_" + goarch, "_GOOS_GOARCH"}, {"_" + goarch, "_GOARCH"}, {"_" + goos, "_GOOS"}} {
			if stem, ok := strings.CutSuffix(name, r[0]); ok {
				if err := copyFile(filepath.Join(u.dir, e.Name()), filepath.Join(u.obj, stem+r[1]+".h")); err != nil {
					return err
				}
				break
			}
		}
	}
	return nil
}

func copyFile(src, dst string) error {
	b, err := readFile(src)
	if err != nil {
		return err
	}
	return writeFile(dst, b)
}

func appendMembers(archive string, members []string) error {
	f, err := openFile(archive, os.O_WRONLY|os.O_APPEND)
	if err != nil {
		return err
	}
	w := bufio.NewWriter(f)
	for _, m := range members {
		if err := writeMember(w, m); err != nil {
			_ = f.Close()
			return err
		}
	}
	if err := w.Flush(); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

func writeMember(w *bufio.Writer, path string) error {
	src, err := openFile(path, os.O_RDONLY)
	if err != nil {
		return err
	}
	defer src.Close()
	st, err := src.Stat()
	if err != nil {
		return err
	}
	name := filepath.Base(path)
	if len(name) > 16 {
		name = name[:16]
	}
	name += strings.Repeat(" ", 16-len(name))
	if _, err := fmt.Fprintf(w, "%s%-12d%-6d%-6d%-8o%-10d`\n", name, 0, 0, 0, 0o644, st.Size()); err != nil {
		return err
	}
	n, err := io.Copy(w, src)
	switch {
	case err != nil:
		return err
	case n != st.Size():
		return fmt.Errorf("archive member %s changed size while copied", path)
	case n%2 == 1:
		return w.WriteByte(0)
	}
	return nil
}
