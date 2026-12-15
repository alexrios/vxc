package app

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"go/token"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/vxc/kit/debug"
	"github.com/versatile-sh/vxc/kit/port"
	"github.com/versatile-sh/vxc/kit/proc"
	"github.com/versatile-sh/vxc/lint/migrate"
)

type delegation struct {
	config      string
	defaults    bool
	linters     []string
	formatters  []string
	generated   string
	exitCode    int
	timeout     time.Duration
	concurrency int
	peerLinters []string
	base        string
	output      migrate.Output
	mod         string
	setup       migrate.LinterSetup

	linterSeverity map[severityKey]string
	reviveSeverity func(string) string
}

type golangciIssue struct {
	FromLinter, Text, Severity string
	Pos                        struct {
		Filename     string
		Line, Column int
	}
	LineRange *port.LineRange
}

var golangciVersion = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`version v?((\d+)\.\d+\S*)`) })

// PeerGolangci is the golangci-lint release whose findings vxlint matches.
const PeerGolangci = "2.15.0"

// InstalledGolangci returns the version of the golangci-lint on the PATH, or "" when none runs.
func InstalledGolangci(ctx context.Context) string {
	bin, err := exec.LookPath("golangci-lint")
	if err != nil {
		return ""
	}
	out, err := proc.Output(exec.CommandContext(ctx, bin, "--version"))
	m := golangciVersion().FindSubmatch(out)
	if err != nil || m == nil {
		return ""
	}
	return string(m[1])
}

// IsPeerGolangci reports whether version is PeerGolangci, a custom build of it included.
func IsPeerGolangci(version string) bool {
	return version == PeerGolangci || strings.HasPrefix(version, PeerGolangci+"-custom-gcl-")
}

var delegateSpan = debug.NewSpan("lint.delegate")

func startDelegate(ctx context.Context, d *delegation, root string, errOut io.Writer) func() ([]port.Finding, error) {
	if d == nil || len(d.linters) == 0 {
		return func() ([]port.Finding, error) { return nil, nil }
	}
	done := make(chan delegated, 1)
	plan := delegateEnv(availableMemory(), ownLimit(), os.Getenv)
	go func() {
		end := delegateSpan.Start()
		r := runDelegate(ctx, d, root, plan)
		end()
		done <- r
	}()
	return func() ([]port.Finding, error) {
		r := <-done
		if r.warning != "" {
			fmt.Fprintln(errOut, r.warning)
		}
		return r.found, r.err
	}
}

type delegated struct {
	found   []port.Finding
	err     error
	warning string
}

func runDelegateFix(ctx context.Context, d *delegation, root string, errOut io.Writer) error {
	if d == nil || len(d.linters) == 0 {
		return nil
	}
	plan := delegateEnv(availableMemory(), ownLimit(), os.Getenv)
	r := runDelegateMode(ctx, d, root, plan, true)
	if r.warning != "" {
		fmt.Fprintln(errOut, r.warning)
	}
	return r.err
}

func runDelegate(ctx context.Context, d *delegation, root string, env []string) delegated {
	return runDelegateMode(ctx, d, root, env, false)
}

func runDelegateMode(ctx context.Context, d *delegation, root string, env []string, applyFix bool) delegated {
	fail := func(err error) delegated {
		return delegated{err: fmt.Errorf("golangci-lint for %s: %w", strings.Join(d.linters, ", "), err)}
	}
	bin, err := exec.LookPath("golangci-lint")
	if err != nil {
		if p := pluginLinters(d); len(p) > 0 {
			return delegated{err: pluginError(d.config, p)}
		}
		return delegated{err: fmt.Errorf("%s enables %s, which vxlint does not run and golangci-lint is not installed to run; install it or pass -delegate=false", d.config, strings.Join(d.linters, ", "))}
	}
	out, err := proc.Output(exec.CommandContext(ctx, bin, "--version"))
	m := golangciVersion().FindSubmatch(out)
	if err != nil {
		return fail(fmt.Errorf("cannot read its version: %w", err))
	}
	if m == nil {
		return fail(fmt.Errorf("cannot read its version from %q", bytes.TrimSpace(out)))
	}
	r := runGolangci(ctx, d, root, env, bin, string(m[2]) != "1", applyFix, fail)
	r.warning = versionWarning(string(m[1]), d.linters)
	return r
}

func runGolangci(ctx context.Context, d *delegation, root string, env []string, bin string, v2, applyFix bool, fail func(error) delegated) delegated {
	cfg, converted, err := d.source(ctx, bin, v2)
	if err != nil {
		return fail(err)
	}
	linters := d.linters
	if converted {
		if linters, err = knownLinters(ctx, bin, linters); err != nil {
			return fail(err)
		}
		if len(linters) == 0 {
			return delegated{}
		}
	}
	data, err := migrate.DelegateConfig(cfg, linters)
	if err != nil {
		return fail(err)
	}
	dir, err := filepath.Abs(filepath.Dir(d.config))
	if err != nil {
		return fail(err)
	}
	tmp, err := tempConfig(dir, data)
	if err != nil {
		return fail(err)
	}
	defer os.Remove(tmp)
	defer proc.OnSignal(func() { _ = os.Remove(tmp) })()
	args := []string{"run", "-c", tmp, "--max-issues-per-linter=0", "--max-same-issues=0", "--issues-exit-code=1"}
	if applyFix {
		args = append(args, "--fix")
	}
	if v2 {
		args = append(args, "--allow-parallel-runners", "--output.json.path=stdout", "--show-stats=false", "--path-mode=abs")
	} else {
		args = append(args, "--allow-parallel-runners", "--out-format=json")
	}
	cmd := exec.CommandContext(ctx, bin, append(args, "./...")...)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), env...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return fail(err)
	}
	release, err := proc.Start(cmd)
	if err != nil {
		return fail(err)
	}
	defer release()
	cwd, _ := os.Getwd()
	var found []port.Finding
	own := map[severityKey]string{}
	decErr := decodeIssues(pipe, func(is golangciIssue) {
		file := is.Pos.Filename
		if !filepath.IsAbs(file) {
			file = filepath.Join(root, file)
		}
		if is.Severity != "" {
			own[severityKey{file: filepath.Clean(file), rule: is.FromLinter, text: is.Text, line: is.Pos.Line, column: is.Pos.Column}] = is.Severity
		}
		f := port.Finding{Pos: token.Position{Filename: display(root, cwd, file), Line: is.Pos.Line, Column: is.Pos.Column}, Rule: is.FromLinter, Message: is.Text}
		if is.LineRange != nil {
			f.Lines = *is.LineRange
		}
		found = append(found, f)
	})
	_, _ = io.Copy(io.Discard, pipe)
	err = cmd.Wait()
	var ee *exec.ExitError
	if errors.As(err, &ee) && ee.ExitCode() == configErrorStatus {
		if p := pluginLinters(d); len(p) > 0 && pluginFailure(stderr.String(), p) {
			return delegated{err: pluginError(d.config, p)}
		}
		return delegated{err: configError{err: errors.New(string(bytes.TrimSpace(stderr.Bytes())))}}
	}
	if err != nil && (!errors.As(err, &ee) || ee.ExitCode() != 1) {
		return fail(fmt.Errorf("%w: %s", err, bytes.TrimSpace(stderr.Bytes())))
	}
	if decErr != nil {
		return fail(fmt.Errorf("output: %w", decErr))
	}
	d.linterSeverity = own
	return delegated{found: found}
}

func versionWarning(version string, linters []string) string {
	if IsPeerGolangci(version) {
		return ""
	}
	return fmt.Sprintf("vxlint: golangci-lint %s is on the PATH, not %s, the version vxlint matches; the findings of %s, which it runs, may differ", version, PeerGolangci, strings.Join(linters, ", "))
}

func (d *delegation) source(ctx context.Context, bin string, v2 bool) (map[string]any, bool, error) {
	switch {
	case !d.defaults:
		return delegateSource(ctx, bin, d.config, v2)
	case v2:
		return map[string]any{"version": "2"}, false, nil
	}
	return map[string]any{}, false, nil
}

func pluginLinters(d *delegation) []string {
	if d.defaults {
		return nil
	}
	cfg, err := migrate.Read(d.config)
	if err != nil {
		return nil
	}
	return migrate.CustomPlugins(cfg, d.linters)
}

func pluginFailure(stderr string, plugins []string) bool {
	for _, p := range plugins {
		if strings.Contains(stderr, "plugin("+p+")") && strings.Contains(stderr, "not found") {
			return true
		}
	}
	return false
}

func pluginError(config string, plugins []string) error {
	return configError{err: fmt.Errorf("%s enables %s, a golangci-lint custom plugin (linters.settings.custom): vxc cannot load plugins, and golangci-lint runs one only from a binary built with `golangci-lint custom` or a build that loads .so goplugins; remove it from the config or run such a golangci-lint for it", config, strings.Join(plugins, ", "))}
}

func decodeIssues(r io.Reader, emit func(golangciIssue)) error {
	dec := json.NewDecoder(r)
	if _, err := dec.Token(); err != nil {
		if errors.Is(err, io.EOF) {
			return nil
		}
		return err
	}
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return err
		}
		if k, _ := key.(string); !strings.EqualFold(k, "Issues") {
			var skip json.RawMessage
			if err := dec.Decode(&skip); err != nil {
				return err
			}
			continue
		}
		if t, err := dec.Token(); err != nil || t == nil {
			if err != nil {
				return err
			}
			continue
		}
		for dec.More() {
			var is golangciIssue
			if err := dec.Decode(&is); err != nil {
				return err
			}
			emit(is)
		}
		if _, err := dec.Token(); err != nil {
			return err
		}
	}
	return nil
}

func knownLinters(ctx context.Context, bin string, linters []string) ([]string, error) {
	known := map[string]bool{}
	for _, kind := range []string{"linters", "formatters"} {
		out, err := proc.Output(exec.CommandContext(ctx, bin, kind, "--json", "--no-config"))
		if err != nil {
			return nil, fmt.Errorf("listing its %s: %w", kind, err)
		}
		var all map[string][]struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal(out, &all); err != nil {
			return nil, fmt.Errorf("listing its %s: %w", kind, err)
		}
		for _, group := range all {
			for _, l := range group {
				known[l.Name] = true
			}
		}
	}
	var out []string
	for _, n := range linters {
		names := []string{n}
		if !known[n] {
			var err error
			if names, err = renamedLinter(ctx, bin, n); err != nil {
				return nil, err
			}
		}
		for _, m := range names {
			if !slices.Contains(out, m) {
				out = append(out, m)
			}
		}
	}
	return out, nil
}

func renamedLinter(ctx context.Context, bin, name string) ([]string, error) {
	dir, err := os.MkdirTemp("", "vxlint-golangci-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	tmp := filepath.Join(dir, ".golangci.yml")
	if err := os.WriteFile(tmp, []byte("linters:\n  disable-all: true\n  enable:\n    - "+name+"\n"), 0o600); err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, bin, "migrate", "-c", tmp, "--skip-validation")
	cmd.Dir = dir
	if out, err := proc.CombinedOutput(cmd); err != nil {
		return nil, fmt.Errorf("translating %s to version 2: %w: %s", name, err, bytes.TrimSpace(out))
	}
	cfg, err := migrate.Read(tmp)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, section := range []string{"linters", "formatters"} {
		m, _ := cfg[section].(map[string]any)
		enabled, _ := m["enable"].([]any)
		for _, e := range enabled {
			if s, ok := e.(string); ok {
				out = append(out, s)
			}
		}
	}
	return out, nil
}

func delegateSource(ctx context.Context, bin, config string, v2 bool) (map[string]any, bool, error) {
	cfg, err := migrate.Read(config)
	switch {
	case err != nil:
		return nil, false, err
	case migrate.V2(cfg) == v2:
		return cfg, false, nil
	case !v2:
		return nil, false, fmt.Errorf("%s is a version 2 config and the golangci-lint on PATH is version 1", config)
	}
	dir, err := os.MkdirTemp("", "vxlint-golangci-")
	if err != nil {
		return nil, false, err
	}
	defer os.RemoveAll(dir)
	tmp := filepath.Join(dir, filepath.Base(config))
	src, err := os.ReadFile(filepath.Clean(config))
	if err == nil {
		err = os.WriteFile(tmp, src, 0o600)
	}
	if err != nil {
		return nil, false, err
	}
	cmd := exec.CommandContext(ctx, bin, "migrate", "-c", tmp, "--skip-validation")
	cmd.Dir = dir
	if out, err := proc.CombinedOutput(cmd); err != nil {
		return nil, false, fmt.Errorf("converting %s to version 2: %w: %s", config, err, bytes.TrimSpace(out))
	}
	cfg, err = migrate.Read(tmp)
	return cfg, true, err
}

func tempConfig(dir string, data []byte) (string, error) {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	path := filepath.Join(dir, ".vxlint-delegate-"+hex.EncodeToString(b[:])+".yml")
	return path, os.WriteFile(path, data, 0o600)
}
