package build

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Objects is a content-keyed cache of the test-variant archives the native build compiles, shared across runs.
type Objects struct {
	dir     string
	now     func() time.Time
	exports sync.Map
	ids     sync.Map
	trim    sync.Once
}

// NewObjects opens the cache in dir, renewing and trimming entries by now; a nil *Objects compiles every time.
func NewObjects(dir string, now func() time.Time) *Objects {
	return &Objects{dir: dir, now: now}
}

// Dir returns the directory the cache keeps its objects in.
func (o *Objects) Dir() string { return o.dir }

const (
	keptPerSlot = 3
	trimEvery   = 24 * time.Hour
	unusedFor   = 5 * 24 * time.Hour
	tmpFor      = time.Hour
)

var compileEnv = []string{"GOOS", "GOARCH", "GOAMD64", "GOARM", "GOARM64", "GO386", "GOPPC64", "GOMIPS", "GOMIPS64", "GORISCV64", "GOWASM", "GOEXPERIMENT", "GOROOT", "GOFIPS140", "GODEBUG", "GOCOMPILEDEBUG", "GOCLOBBERDEADHASH", "GOSSAFUNC", "GOSSADIR"}

func (o *Objects) compilerID(ctx context.Context, tools string, env []string) (string, error) {
	if id, ok := o.ids.Load(tools); ok {
		return id.(string), nil
	}
	out, err := toolOutput(ctx, filepath.Join(tools, "compile"), env, "-V=full")
	if err != nil {
		return "", err
	}
	id := string(bytes.TrimSpace(out))
	o.ids.Store(tools, id)
	return id, nil
}

func (o *Objects) key(ctx context.Context, c compiler, pkg string, cfg importcfg, args, files []string) (string, error) {
	id, err := o.compilerID(ctx, c.tools, c.env)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	fmt.Fprintf(h, "vxtest compile 1\x00format %s\x00%s\x00%s\x00%s\x00", Format, id, pkg, strings.Join(args, "\x00"))
	fmt.Fprintf(h, "tags %s\x00", strings.Join(c.tags, ","))
	for _, e := range c.env {
		if name, _, _ := strings.Cut(e, "="); slices.Contains(compileEnv, name) {
			fmt.Fprintf(h, "env %s\x00", e)
		}
	}
	for _, f := range files {
		sum, err := fileSum(f)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(h, "file %s %s\x00", strings.Replace(f, c.work, "$WORK", 1), sum)
	}
	paths := make([]string, 0, len(cfg))
	for p := range cfg {
		paths = append(paths, p)
	}
	slices.Sort(paths)
	for _, p := range paths {
		sum, err := o.exportSum(cfg[p], c.work)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(h, "import %s %s\x00", p, sum)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func (o *Objects) exportSum(archive, work string) (string, error) {
	if strings.HasPrefix(archive, work+string(filepath.Separator)) {
		return exportData(archive)
	}
	if s, ok := o.exports.Load(archive); ok {
		return s.(string), nil
	}
	s, err := exportData(archive)
	if err != nil {
		return "", err
	}
	o.exports.Store(archive, s)
	return s, nil
}

var errNoExport = errors.New("no export data")

func exportData(archive string) (string, error) {
	f, err := openFile(archive, os.O_RDONLY)
	if err != nil {
		return "", err
	}
	defer f.Close()
	head := make([]byte, 8+60)
	if _, err := io.ReadFull(f, head); err != nil {
		return "", err
	}
	if string(head[:8]) != "!<arch>\n" || strings.TrimRight(string(head[8:24]), " /") != "__.PKGDEF" {
		return "", fmt.Errorf("%s: %w", archive, errNoExport)
	}
	size, err := strconv.ParseInt(strings.TrimSpace(string(head[8+48:8+58])), 10, 64)
	if err != nil {
		return "", err
	}
	data := make([]byte, size)
	if _, err := io.ReadFull(f, data); err != nil {
		return "", err
	}
	i := bytes.Index(data, []byte("\n$$B\n"))
	if i < 0 {
		return "", fmt.Errorf("%s: %w", archive, errNoExport)
	}
	sum := sha256.Sum256(data[i:])
	return hex.EncodeToString(sum[:]), nil
}

func fileSum(path string) (string, error) {
	f, err := openFile(path, os.O_RDONLY)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func (o *Objects) slot(test, pkg string) string {
	sum := sha256.Sum256([]byte(test + "\x00" + pkg))
	return filepath.Join(o.dir, hex.EncodeToString(sum[:8]))
}

func (o *Objects) take(slot, key, out string) bool {
	entry := filepath.Join(slot, key+".a")
	if place(entry, out) != nil {
		return false
	}
	t := o.now()
	_ = os.Chtimes(entry, t, t)
	return true
}

func (o *Objects) trimOld() {
	marker := filepath.Join(o.dir, "trim.txt")
	now := o.now()
	if info, err := os.Stat(marker); err == nil && now.Sub(info.ModTime()) < trimEvery {
		return
	}
	slots, err := os.ReadDir(o.dir)
	if err != nil {
		return
	}
	for _, sl := range slots {
		if !sl.IsDir() {
			continue
		}
		dir := filepath.Join(o.dir, sl.Name())
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			info, err := e.Info()
			if err != nil {
				continue
			}
			age := now.Sub(info.ModTime())
			if strings.HasSuffix(e.Name(), ".a") && age > unusedFor || strings.HasPrefix(e.Name(), ".tmp-") && age > tmpFor {
				_ = os.Remove(filepath.Join(dir, e.Name()))
			}
		}
		_ = os.Remove(dir)
	}
	if os.WriteFile(marker, nil, 0o600) == nil {
		_ = os.Chtimes(marker, now, now)
	}
}

func place(src, dst string) error {
	if os.Link(src, dst) == nil {
		return nil
	}
	in, err := openFile(src, os.O_RDONLY)
	if err != nil {
		return err
	}
	defer in.Close()
	w, err := openFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL)
	if err != nil {
		return err
	}
	_, err = io.Copy(w, in)
	if err == nil {
		err = w.Sync()
	}
	if cerr := w.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(dst)
	}
	return err
}

func (o *Objects) keep(slot, key, out string) {
	if os.MkdirAll(slot, 0o750) != nil {
		return
	}
	tmp, err := os.CreateTemp(slot, ".tmp-")
	if err != nil {
		return
	}
	tmp.Close()
	_ = os.Remove(tmp.Name())
	if place(out, tmp.Name()) != nil {
		return
	}
	if os.Rename(tmp.Name(), filepath.Join(slot, key+".a")) != nil {
		_ = os.Remove(tmp.Name())
		return
	}
	o.prune(slot)
}

func (o *Objects) prune(slot string) {
	entries, err := os.ReadDir(slot)
	if err != nil {
		return
	}
	type aged struct {
		name string
		mod  time.Time
	}
	var all []aged
	for _, e := range entries {
		if info, err := e.Info(); err == nil && strings.HasSuffix(e.Name(), ".a") {
			all = append(all, aged{e.Name(), info.ModTime()})
		}
	}
	slices.SortFunc(all, func(a, b aged) int { return b.mod.Compare(a.mod) })
	for _, a := range all[min(keptPerSlot, len(all)):] {
		_ = os.Remove(filepath.Join(slot, a.name))
	}
}

func (c compiler) cached(ctx context.Context, pkg string, cfg importcfg, args, files []string, out string) (bool, func()) {
	if c.objs == nil {
		return false, func() {}
	}
	c.objs.trim.Do(c.objs.trimOld)
	key, err := c.objs.key(ctx, c, pkg, cfg, args, files)
	if err != nil {
		return false, func() {}
	}
	slot := c.objs.slot(c.test, pkg)
	if c.objs.take(slot, key, out) {
		return true, func() {}
	}
	return false, func() {
		if again, err := c.objs.key(ctx, c, pkg, cfg, args, files); ctx.Err() == nil && err == nil && again == key {
			c.objs.keep(slot, key, out)
		}
	}
}
