package build

import (
	"context"
	"encoding/json"
	"fmt"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strings"
)

func (b *Batch) buildVariants(ctx context.Context, c compiler, in Instrument, env map[string]string, paths []string, cfg importcfg, work string) error {
	todo := slices.Clone(paths)
	done := map[string]bool{}
	for len(todo) > 0 {
		var next []string
		for _, path := range todo {
			if !b.variantReady(c.test, path, todo, done) {
				next = append(next, path)
				continue
			}
			if err := b.buildVariant(ctx, c, in, env, path, cfg, work); err != nil {
				return err
			}
			done[path] = true
		}
		if len(next) == len(todo) {
			return fmt.Errorf("%w: test variants of %v depend on each other", ErrUnsupported, next)
		}
		todo = next
	}
	return nil
}

func (b *Batch) variantReady(test, path string, pending []string, done map[string]bool) bool {
	l, _, _ := b.entry(test, path)
	for _, d := range l.Deps {
		plainDep, _, _ := strings.Cut(d, " [")
		if plainDep != path && slices.Contains(pending, plainDep) && !done[plainDep] {
			return false
		}
	}
	return true
}

func (b *Batch) buildVariant(ctx context.Context, c compiler, in Instrument, env map[string]string, path string, cfg importcfg, work string) error {
	l, _, _ := b.entry(c.test, path)
	switch {
	case l.Standard || len(l.CgoFiles) > 0 || len(l.CFiles) > 0 || len(l.SysoFiles) > 0 || b.graph == nil && slices.Contains(l.Imports, "embed") || len(l.GoFiles) == 0:
		return fmt.Errorf("%w: test variant of %s", ErrUnsupported, path)
	case b.sched != nil && len(in.Overlay) > 0:
		return unsupported("-overlay with the test variant of %s", path)
	case b.sched != nil && in.Cover != nil:
		return unsupported("coverage with the test variant of %s", path)
	}
	for raw, final := range l.ImportMap {
		if raw != plain(final) {
			return fmt.Errorf("%w: test variant of %s remaps imports", ErrUnsupported, path)
		}
	}
	var mod struct{ Path, GoVersion string }
	if len(l.Module) > 0 && string(l.Module) != "null" {
		if err := json.Unmarshal(l.Module, &mod); err != nil {
			return err
		}
	}
	vc := c
	vc.lang = lang(strings.TrimPrefix(mod.GoVersion, "go"))
	if vc.lang == "" {
		vc.lang = "go1.16"
	}
	userPkg := Package{ImportPath: path, Dir: l.Dir, ModulePath: mod.Path, GoVersion: mod.GoVersion}
	var err error
	if vc.user, err = in.userFlags(userPkg); err != nil {
		return err
	}
	files, extra := abs(l.Dir, l.GoFiles), in.gcflags(env["GOOS"], env["GOARCH"])
	if in.covers(path) {
		name, err := packageName(files[0])
		if err != nil {
			return err
		}
		var coveragecfg string
		if files, coveragecfg, err = vc.cover(ctx, "dep-"+strings.NewReplacer("/", "_", ".", "_").Replace(path), path, name, mod.Path, in.Cover.Mode, files); err != nil {
			return err
		}
		extra = append(extra, "-coveragecfg="+coveragecfg)
	}
	u := asmUnit{pkg: path, dir: l.Dir, obj: filepath.Join(work, strings.NewReplacer("/", "_", ".", "_").Replace(path)+".obj"), sfiles: l.SFiles, tags: in.FileTags()}
	asmExtra, err := vc.prepareAsm(ctx, u, env)
	if err != nil {
		return err
	}
	embedExtra, err := b.variantEmbeds(vc, path)
	if err != nil {
		return err
	}
	out, err := vc.compile(ctx, path, in.read(cfg, l.Imports), files, u.complete(), slices.Concat(extra, asmExtra, embedExtra)...)
	if err != nil {
		return described(err, path+" ["+vc.test+".test]")
	}
	if err := vc.finishAsm(ctx, u, env, out); err != nil {
		return err
	}
	cfg[path] = out
	return nil
}

func (b *Batch) variantEmbeds(c compiler, path string) ([]string, error) {
	if b.graph == nil {
		return nil, nil
	}
	n, ok := b.graph.nodes[path+" ["+c.test+".test]"]
	if !ok {
		n, ok = b.graph.nodes[path]
	}
	if !ok {
		return nil, unsupported("%s was not reported by go list", path)
	}
	flags, _, _, err := (&schedBatch{env: b.env, c: c}).embedded(n, strings.NewReplacer("/", "_", ".", "_").Replace(path))
	return flags, err
}

func packageName(file string) (string, error) {
	f, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.PackageClauseOnly)
	if err != nil {
		return "", err
	}
	return f.Name.Name, nil
}
