package gomodguardv2

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/mod/modfile"
)

const (
	blockedInList      = "import of package `%s` is blocked because the module is in the blocked modules list."
	blockedLocalChange = "import of package `%s` is blocked because the module has a local replace directive."
)

type config struct {
	allowed      []allowedModule
	blocked      []blockedModule
	localReplace bool
}

func (c *config) initMatchers() error {
	for i := range c.allowed {
		m, err := compileMatcher(c.allowed[i].matchType, c.allowed[i].module)
		if err != nil {
			return fmt.Errorf("failed compiling allowed matcher for '%s': %w", c.allowed[i].module, err)
		}
		c.allowed[i].matcher = m
	}
	for i := range c.blocked {
		m, err := compileMatcher(c.blocked[i].matchType, c.blocked[i].module)
		if err != nil {
			return fmt.Errorf("failed compiling blocked matcher for '%s': %w", c.blocked[i].module, err)
		}
		c.blocked[i].matcher = m
	}
	return nil
}

type blockedSet struct {
	modules  []string
	byModule map[string][]string
}

func (c *config) block(f *modfile.File) *blockedSet {
	blocked := make(map[string][]string, len(f.Require))
	current := f.Module.Mod.Path
	blockedIdx := newRuleIndex(c.blocked, func(r blockedModule) string { return r.module }, func(r blockedModule) matchType { return r.matchType }, func(r blockedModule) matcher { return r.matcher })
	allowedIdx := newRuleIndex(c.allowed, func(r allowedModule) string { return r.module }, func(r allowedModule) matchType { return r.matchType }, func(r allowedModule) matcher { return r.matcher })
	for _, req := range f.Require {
		name, version := strings.TrimSpace(req.Mod.Path), strings.TrimSpace(req.Mod.Version)
		rule, matched := blockedIdx.best(name)
		if matched && rule.recommends(current) {
			matched = false
		}
		if matched {
			isBlocked, err := rule.checkVersion(version)
			if err != nil {
				blocked[name] = append(blocked[name], fmt.Sprintf("%s unable to parse version `%s`: %s", blockedInList, version, err))
				continue
			}
			matched = isBlocked
		}
		if matched {
			blocked[name] = append(blocked[name], fmt.Sprintf("%s %s", blockedInList, rule.blockReason(version)))
			continue
		}
		if len(c.allowed) == 0 {
			continue
		}
		allowed := false
		var wrongVersion *allowedModule
		if rule, ok := allowedIdx.best(name); ok {
			ok, err := rule.checkVersion(version)
			switch {
			case err != nil:
				blocked[name] = append(blocked[name], fmt.Sprintf("import of package `%%s` is blocked because the module version `%s` could not be parsed: %s", version, err))
				allowed = true
			case ok:
				allowed = true
			default:
				wrongVersion = &rule
			}
		}
		if !allowed {
			blocked[name] = append(blocked[name], fmt.Sprintf("import of package `%%s` is blocked because %s", wrongVersion.notAllowedReason(version)))
		}
	}
	if c.localReplace {
		for _, r := range f.Replace {
			if isBlockedLocalReplace(r) {
				blocked[r.Old.Path] = append(blocked[r.Old.Path], blockedLocalChange)
			}
		}
	}
	set := &blockedSet{byModule: blocked}
	for m := range blocked {
		set.modules = append(set.modules, m)
	}
	slices.Sort(set.modules)
	return set
}

func (s *blockedSet) reasons(pkg string) []string {
	for _, m := range s.modules {
		if !inModule(pkg, m) {
			continue
		}
		out := make([]string, 0, len(s.byModule[m]))
		for _, r := range s.byModule[m] {
			out = append(out, fmt.Sprintf(r, pkg))
		}
		return out
	}
	return nil
}

func isBlockedLocalReplace(r *modfile.Replace) bool {
	if r.New.Path == "" || r.New.Version != "" {
		return false
	}
	path := r.New.Path
	if !filepath.IsAbs(path) {
		wd, err := os.Getwd()
		if err != nil {
			wd = "."
		}
		path = filepath.Join(wd, path)
	}
	return !isModuleAtPath(path, r.Old.Path)
}

func isModuleAtPath(path, moduleName string) bool {
	data, err := os.ReadFile(filepath.Clean(filepath.Join(path, "go.mod")))
	if err != nil {
		return false
	}
	mf, err := modfile.Parse("go.mod", data, nil)
	return err == nil && mf.Module.Mod.Path == moduleName
}

func inModule(pkg, mod string) bool {
	pkgPart, modPart := strings.Split(pkg, "/"), strings.Split(mod, "/")
	matches := 0
	for i, m := range modPart {
		if len(pkgPart) > i && pkgPart[i] == m {
			matches++
		}
	}
	if matches != len(modPart) {
		return false
	}
	return len(pkgPart) <= len(modPart) || !startsWithVersion(pkgPart[len(modPart)])
}

func startsWithVersion(s string) bool {
	return len(s) > 1 && s[0] == 'v' && s[1] >= '0' && s[1] <= '9'
}
