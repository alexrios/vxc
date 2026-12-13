package app

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/daixiang0/gci/pkg/section"
	"golang.org/x/mod/modfile"

	"github.com/versatile-sh/vxc/fmt/config"
	"github.com/versatile-sh/vxc/fmt/migrate"
)

var checked = []string{config.Gci, config.GoFmt, config.GoFumpt, config.GoImports, config.Golines}

// Reproduced returns the formatters of the golangci-lint config at golangci that Check reports exactly as golangci-lint
// run does from root; one it cannot reproduce stays with golangci-lint.
func Reproduced(root, golangci string) []string {
	res, err := migrate.Migrate(golangci)
	if err != nil || res.Config == "" {
		return nil
	}
	cfg, err := config.Parse([]byte(res.Config))
	if err != nil {
		return nil
	}
	var out []string
	for _, n := range checked {
		if cfg.Enabled(n) && reproduces(res, cfg, root, n) {
			out = append(out, n)
		}
	}
	return out
}

func reproduces(res *migrate.Result, cfg *config.Config, root, name string) bool {
	for _, n := range res.Notes {
		switch {
		case n.Status == "partial" && n.Setting == "settings."+name:
			return false
		case n.Status == "unsupported" && strings.Contains(n.Setting, "."):
			return false
		}
	}
	switch name {
	case config.GoFumpt:
		if _, ok := goModOf(root); !ok {
			return false
		}
		_, ok := langVersion(root, res.RunGo)
		return ok
	case config.Gci:
		_, ok := goModOf(root)
		return ok && gciPlacesEveryImport(cfg.Settings.Gci)
	}
	return true
}

func gciPlacesEveryImport(s config.GciSettings) bool {
	sections, err := section.Parse(s.Sections)
	if err != nil {
		return true
	}
	return sections == nil || slices.ContainsFunc(sections, func(sec section.Section) bool { return sec.Type() == section.DefaultType })
}

func golangciLocalModule(cfg *config.Config, dir string) error {
	if !cfg.Enabled(config.Gci) {
		return nil
	}
	cfg.Settings.Gci.GolangciStandard = true
	if mf, ok := goModOf(dir); ok && mf.Module != nil {
		cfg.Settings.Gci.LocalModule = mf.Module.Mod.Path
		return nil
	}
	sections, _ := section.Parse(cfg.Settings.Gci.Sections)
	if slices.ContainsFunc(sections, func(s section.Section) bool { return s.Type() == section.LocalModuleType }) {
		return fmt.Errorf("settings.gci: the localmodule section needs a go.mod in %s or above, as golangci-lint reads it", dir)
	}
	return nil
}

func goModOf(dir string) (*modfile.File, bool) {
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	for d, prev := dir, ""; d != prev; d, prev = filepath.Dir(d), d {
		data, err := os.ReadFile(filepath.Clean(filepath.Join(d, "go.mod")))
		if err != nil {
			continue
		}
		mf, err := modfile.Parse("go.mod", data, nil)
		return mf, err == nil
	}
	return nil, false
}

func langVersion(root, runGo string) (string, bool) {
	if runGo != "" {
		return runGo, true
	}
	mf, ok := goModOf(root)
	switch {
	case !ok:
		return "", false
	case mf.Toolchain != nil && strings.HasPrefix(mf.Toolchain.Name, "go1"):
		return trimPrerelease(mf.Toolchain.Name), true
	case mf.Go != nil && mf.Go.Version != "":
		return mf.Go.Version, true
	}
	return "", false
}

func trimPrerelease(v string) string {
	raw := strings.TrimPrefix(v, "go")
	if i := strings.IndexFunc(raw, func(r rune) bool { return (r < '0' || r > '9') && r != '.' }); i >= 0 {
		raw = raw[:i]
	}
	return raw
}
