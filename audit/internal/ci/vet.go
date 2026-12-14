package ci

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/versatile-sh/vxc/audit/report"
)

var vetFlags = []string{"-atomic", "-bools", "-buildtag", "-directive", "-errorsas", "-ifaceassert", "-nilfunc", "-printf", "-slog", "-stdversion", "-stringintconv", "-tests"}

const vetAnalyzers = "atomic,bools,buildtag,directive,errorsas,ifaceassert,nilfunc,printf,slog,stdversion,stringintconv,tests"

const ruleLint = "VXA406"

type lintFinding struct {
	File    string `json:"file"`
	Line    int    `json:"line"`
	Rule    string `json:"rule"`
	Message string `json:"message"`
}

// FindLinter returns the vxlint executable: opts.Linter, then next to this executable, then on PATH.
func FindLinter(opts Options) string {
	if opts.Linter != "" {
		return opts.Linter
	}
	if self, err := os.Executable(); err == nil {
		if p := filepath.Join(filepath.Dir(self), "vxlint"); isFile(p) {
			return p
		}
	}
	if p, err := exec.LookPath("vxlint"); err == nil {
		return p
	}
	return ""
}

func isFile(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func runLinter(ctx context.Context, opts Options, bin string, args ...string) ([]lintFinding, error) {
	cmd := commandContext(ctx, opts, bin, append([]string{"-format", "json"}, args...)...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	var found []lintFinding
	if jerr := json.Unmarshal(out.Bytes(), &found); jerr != nil {
		if err == nil {
			err = jerr
		}
		return nil, err
	}
	return found, nil
}

func vetWithLinter(ctx context.Context, opts Options, bin string, dirs map[string]string) (map[string]string, error) {
	found, err := runLinter(ctx, opts, bin, "-rules", "none", "-typed", vetAnalyzers, opts.Dir)
	if err != nil {
		return nil, err
	}
	byDir := map[string]string{}
	for path, dir := range dirs {
		byDir[filepath.Clean(dir)] = path
	}
	sections := map[string][]string{}
	for _, f := range found {
		file := f.File
		if !filepath.IsAbs(file) {
			file = filepath.Join(opts.Dir, file)
		}
		if path, ok := byDir[filepath.Dir(file)]; ok {
			rel, rerr := filepath.Rel(opts.Dir, file)
			if rerr != nil {
				rel = file
			}
			sections[path] = append(sections[path], sprintf("%s:%d: %s", rel, f.Line, f.Message))
		}
	}
	failed := map[string]string{}
	for path, lines := range sections {
		sort.Strings(lines)
		failed[path] = strings.Join(lines, "\n")
	}
	return failed, nil
}

// LintFindings runs the whole vxlint ruleset over the module and returns what it reports as warnings.
func LintFindings(ctx context.Context, opts Options) ([]report.Finding, error) {
	bin := FindLinter(opts)
	if bin == "" {
		return nil, errNoLinter
	}
	found, err := runLinter(ctx, opts, bin, opts.Dir)
	if err != nil {
		return nil, err
	}
	out := []report.Finding{}
	for _, f := range found {
		file := f.File
		if filepath.IsAbs(file) {
			if rel, err := filepath.Rel(opts.Dir, file); err == nil {
				file = rel
			}
		}
		out = append(out, report.Finding{Rule: ruleLint, Name: "lint-" + f.Rule, Severity: report.Warning, File: file, Line: f.Line, Message: f.Message})
	}
	return out, nil
}

// Vet runs the checks go test runs before a package's tests, with vxlint when found and go vet otherwise, and returns the report of each package that fails them keyed by import path.
func Vet(ctx context.Context, opts Options, paths []string, dirs map[string]string) map[string]string {
	if len(paths) == 0 {
		return map[string]string{}
	}
	bin := FindLinter(opts)
	if bin == "" {
		opts.logf("vet: vxlint not found, using go vet")
		return goVet(ctx, opts, paths)
	}
	failed, err := vetWithLinter(ctx, opts, bin, dirs)
	if err != nil {
		opts.logf("vet: %s failed (%v), using go vet", bin, err)
		return goVet(ctx, opts, paths)
	}
	return failed
}

func goVet(ctx context.Context, opts Options, paths []string) map[string]string {
	failed := map[string]string{}
	args := append(append([]string{"vet"}, vetFlags...), paths...)
	out, err := goRun(ctx, opts, args)
	if err == nil {
		return failed
	}
	current := ""
	var section []string
	flush := func() {
		if current != "" && len(section) > 0 {
			failed[current] = strings.Join(section, "\n")
		}
	}
	for _, line := range strings.Split(string(out), "\n") {
		if header, ok := strings.CutPrefix(line, "# "); ok {
			flush()
			current, _, _ = strings.Cut(header, " [")
			current = strings.TrimSuffix(current, "_test")
			section = nil
			continue
		}
		if strings.TrimSpace(line) != "" {
			section = append(section, line)
		}
	}
	flush()
	if len(failed) == 0 {
		failed[paths[0]] = strings.TrimSpace(string(out))
	}
	return failed
}
