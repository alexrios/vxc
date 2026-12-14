package load

import (
	"errors"
	"go/build"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/mod/module"
)

type sourceInfo struct {
	imports, testImports, xtestImports []string
	embeds, testEmbeds, xtestEmbeds    []string
	noGo                               bool
}

func (l *loader) read(p *Package) *sourceInfo {
	id, fp, cached := l.cacheKey(p.Dir)
	scope := ""
	info, ok := (*sourceInfo)(nil), false
	if cached {
		scope = l.dirScope(p.Dir, p.Module)
		info, ok = readCache(l.idx, scope, id, fp, p)
	}
	if !ok {
		info = l.readDir(p)
		if cached {
			writeCache(l.idx, scope, id, fp, p, info)
		}
	}
	var err error
	p.EmbedFiles, err = resolveEmbed(p.Dir, info.embeds)
	p.setErr(err)
	if p.root && l.cfg.Tests {
		var testErr, xtestErr error
		p.TestEmbedFiles, testErr = resolveEmbed(p.Dir, info.testEmbeds)
		p.XTestEmbeds, xtestErr = resolveEmbed(p.Dir, info.xtestEmbeds)
		p.setErr(errors.Join(testErr, xtestErr))
	}
	return info
}

func (l *loader) readDir(p *Package) *sourceInfo {
	if l.fast != nil {
		if d, ok := l.fast.scanDir(p.Dir, l.entries(p.Dir)); ok {
			p.Name = d.name
			p.GoFiles, p.TestGoFiles, p.XTestGoFiles = d.goFiles, d.testFiles, d.xtestFiles
			return &sourceInfo{
				imports: d.imports, testImports: d.testImports, xtestImports: d.xtestImports,
				embeds: d.embeds, testEmbeds: d.testEmbeds, xtestEmbeds: d.xtestEmbeds,
			}
		}
	}
	bp, err := l.ctx.ImportDir(p.Dir, 0)
	info := &sourceInfo{}
	if bp == nil {
		p.setErr(err)
		return info
	}
	var noGo *build.NoGoError
	if errors.As(err, &noGo) {
		info.noGo = true
	}
	p.setErr(err)
	p.Name = bp.Name
	p.GoFiles, p.CgoFiles, p.TestGoFiles, p.XTestGoFiles = bp.GoFiles, bp.CgoFiles, bp.TestGoFiles, bp.XTestGoFiles
	p.SFiles, p.SysoFiles = bp.SFiles, bp.SysoFiles
	p.Cgo = len(bp.CgoFiles) > 0
	info.imports, info.testImports, info.xtestImports = bp.Imports, bp.TestImports, bp.XTestImports
	info.embeds, info.testEmbeds, info.xtestEmbeds = bp.EmbedPatterns, bp.TestEmbedPatterns, bp.XTestEmbedPatterns
	p.setErr(fileCollision(bp))
	p.setErr(foreignSources(bp))
	return info
}

func foreignSources(bp *build.Package) error {
	if len(bp.CgoFiles) > 0 || len(bp.SwigFiles) > 0 || len(bp.SwigCXXFiles) > 0 {
		return nil
	}
	for _, k := range []struct {
		kind  string
		files []string
	}{{"C", bp.CFiles}, {"C++", bp.CXXFiles}, {"Objective-C", bp.MFiles}, {"Fortran", bp.FFiles}} {
		if len(k.files) > 0 {
			return errorf("%s source files not allowed when not using cgo or SWIG: %s", k.kind, strings.Join(k.files, " "))
		}
	}
	return nil
}

func fileCollision(bp *build.Package) error {
	seen := map[string]string{}
	for _, list := range [][]string{bp.GoFiles, bp.CgoFiles, bp.TestGoFiles, bp.XTestGoFiles, bp.IgnoredGoFiles} {
		for _, f := range list {
			fold := strings.ToLower(f)
			if other, ok := seen[fold]; ok && other != f {
				return errorf("case-insensitive file name collision: %q and %q", other, f)
			}
			seen[fold] = f
		}
	}
	return nil
}

var cgoNoSyscall = map[string]bool{"runtime/cgo": true, "runtime/race": true, "runtime/msan": true, "runtime/asan": true}

func (l *loader) resolveAll(p *Package, info *sourceInfo) {
	p.Imports, p.Imported = l.importList(p, info.imports)
	var implicit []string
	if p.Cgo {
		implicit = append(implicit, "unsafe")
		if !p.Standard || p.ImportPath != "runtime/cgo" {
			implicit = append(implicit, "runtime/cgo")
		}
		if !p.Standard || !cgoNoSyscall[p.ImportPath] {
			implicit = append(implicit, "syscall")
		}
	}
	if p.Name == "main" {
		implicit = append(implicit, "runtime")
	}
	implicit = append(implicit, l.simd(info.imports)...)
	for _, path := range implicit {
		if !slices.ContainsFunc(p.Imported, func(q *Package) bool { return q.ImportPath == path }) {
			p.Imported = append(p.Imported, l.dep(p, path))
		}
	}
	if p.root && l.cfg.Tests {
		p.TestImports, p.testDirect = l.importList(p, info.testImports)
		p.testDirect = append(p.testDirect, l.depsOf(p, l.simd(info.testImports))...)
		p.XTestImports, p.xtestDirect = l.importList(p, info.xtestImports)
		p.xtestDirect = append(p.xtestDirect, l.depsOf(p, l.simd(info.xtestImports))...)
	}
}

func (l *loader) simd(imports []string) []string {
	if (l.cfg.GOARCH == "amd64" || l.cfg.GOARCH == "arm64" || l.cfg.GOARCH == "wasm") && slices.Contains(imports, "simd") {
		return []string{"simd/internal/bridge"}
	}
	return nil
}

func (l *loader) depsOf(p *Package, paths []string) []*Package {
	var out []*Package
	for _, path := range paths {
		out = append(out, l.dep(p, path))
	}
	return out
}

func (l *loader) importList(p *Package, raw []string) ([]string, []*Package) {
	paths := make([]string, len(raw))
	var direct []*Package
	for i, imp := range raw {
		paths[i] = imp
		if imp == "C" {
			continue
		}
		q := l.dep(p, imp)
		paths[i] = q.ImportPath
		if q.ImportPath != imp {
			if p.ImportMap == nil {
				p.ImportMap = map[string]string{}
			}
			p.ImportMap[imp] = q.ImportPath
		}
		direct = append(direct, q)
	}
	return paths, direct
}

func (l *loader) dep(p *Package, imp string) *Package {
	if imp == p.ImportPath {
		return p
	}
	if build.IsLocalImport(imp) {
		p.setErr(errorf("local import %q in non-local package", imp))
	}
	r := l.resolve(imp, p.Standard)
	if r.err != nil {
		l.mu.Lock()
		defer l.mu.Unlock()
		if q, ok := l.pkgs[r.path]; ok {
			return q
		}
		q := failed(r.path, r.err)
		l.pkgs[r.path] = q
		return q
	}
	if !allowedInternal(p.ImportPath, r.path, p.Standard, r.std) {
		p.setErr(errorf("use of internal package %s not allowed", r.path))
	}
	return l.packageFor(r.path, r.dir, r.mod, r.std)
}

func resolveEmbed(dir string, patterns []string) ([]string, error) {
	byPattern, err := ResolveEmbedPatterns(dir, patterns)
	if err != nil || len(byPattern) == 0 {
		return nil, err
	}
	var out []string
	for _, files := range byPattern {
		out = append(out, files...)
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}

// ResolveEmbedPatterns maps each //go:embed pattern of the package in dir to its sorted files, relative to dir,
// with go's rules and error texts; it is the Patterns half of a compiler embedcfg.
func ResolveEmbedPatterns(dir string, patterns []string) (map[string][]string, error) {
	out := map[string][]string{}
	dirOK := map[string]bool{}
	for _, pattern := range patterns {
		if _, done := out[pattern]; done {
			continue
		}
		glob, all := strings.CutPrefix(pattern, "all:")
		if _, err := path.Match(glob, ""); err != nil || glob == "." || !fs.ValidPath(glob) {
			return nil, errorf("pattern %s: invalid pattern syntax", pattern)
		}
		match, err := filepath.Glob(quoteGlob(dir+string(filepath.Separator)) + filepath.FromSlash(glob))
		if err != nil {
			return nil, err
		}
		var list []string
		for _, file := range match {
			rel := filepath.ToSlash(file[len(dir)+1:])
			info, err := os.Lstat(file)
			if err != nil {
				return nil, err
			}
			if err := embedPath(dir, file, rel, info, dirOK); err != nil {
				return nil, errorf("pattern %s: %w", pattern, err)
			}
			switch {
			case info.Mode().IsRegular():
				list = append(list, rel)
			case info.IsDir():
				files, err := embedDir(dir, file, rel, all)
				if err != nil {
					return nil, errorf("pattern %s: %w", pattern, err)
				}
				list = append(list, files...)
			default:
				return nil, errorf("pattern %s: cannot embed irregular file %s", pattern, rel)
			}
		}
		if len(list) == 0 {
			return nil, errorf("pattern %s: no matching files found", pattern)
		}
		slices.Sort(list)
		out[pattern] = slices.Compact(list)
	}
	return out, nil
}

func embedPath(pkgDir, file, rel string, info fs.FileInfo, dirOK map[string]bool) error {
	what := "file"
	if info.IsDir() {
		what = "directory"
	}
	for d := file; len(d) > len(pkgDir)+1 && !dirOK[d]; d = filepath.Dir(d) {
		if regular(filepath.Join(d, "go.mod")) {
			return errorf("cannot embed %s %s: in different module", what, rel)
		}
		if d != file {
			if fi, err := os.Lstat(d); err == nil && !fi.IsDir() {
				return errorf("cannot embed %s %s: in non-directory %s", what, rel, d[len(pkgDir)+1:])
			}
		}
		dirOK[d] = true
		if elem := filepath.Base(d); badEmbedName(elem) {
			if d == file {
				return errorf("cannot embed %s %s: invalid name %s", what, rel, elem)
			}
			return errorf("cannot embed %s %s: in invalid directory %s", what, rel, elem)
		}
	}
	return nil
}

func embedDir(pkgDir, root, rootRel string, all bool) ([]string, error) {
	var list []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel := filepath.ToSlash(p[len(pkgDir)+1:])
		name := d.Name()
		if p != root && (badEmbedName(name) || ((name[0] == '.' || name[0] == '_') && !all)) {
			if d.IsDir() {
				return fs.SkipDir
			}
			if name[0] == '.' || name[0] == '_' {
				return nil
			}
			return errorf("cannot embed file %s: invalid name %s", rel, name)
		}
		if d.IsDir() {
			if p != root && regular(filepath.Join(p, "go.mod")) {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type().IsRegular() {
			list = append(list, rel)
		}
		return nil
	})
	if err == nil && len(list) == 0 {
		err = errorf("cannot embed directory %s: contains no embeddable files", rootRel)
	}
	return list, err
}

func badEmbedName(name string) bool {
	if module.CheckFilePath(name) != nil {
		return true
	}
	switch name {
	case "", ".bzr", ".hg", ".git", ".svn":
		return true
	}
	return false
}

func quoteGlob(s string) string {
	if !strings.ContainsAny(s, `*?[\`) {
		return s
	}
	var b strings.Builder
	for _, c := range s {
		switch c {
		case '*', '?', '[', '\\':
			b.WriteByte('\\')
		}
		b.WriteRune(c)
	}
	return b.String()
}
