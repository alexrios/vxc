package conformance

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/versatile-sh/vxc/kit/peers"
)

// Linters maps a vxlint rule to the golangci-lint linter it ports.
var Linters = map[string]string{"no-init": "gochecknoinits", "forbid-call": "forbidigo", "deny-import": "depguard", "nolint-unused": "nolintlint", "blank-assign": "dogsled", "max-line-length": "lll", "decl-groups": "grouper", "file-header": "goheader", "gosmopolitan": "gosmopolitan", "named-result": "nonamedreturns", "import-policy": "depguard"}

// VlintRules are the vxlint rules ported from vlint, each run there with the flag of its name without dashes.
var VlintRules = []string{"doc-comment", "adr-ref", "clock-seam", "env-root", "layout"}

var (
	location = regexp.MustCompile(`^(\S+\.go):(\d+):(\d+): (.*)$`)
	crashed  = regexp.MustCompile(`(?m)^(panic: |fatal error: |goroutine \d+ \[)`)
)

type ran struct {
	stdout, stderr []byte
	exit           int
}

// Crashed reports whether a program's output holds a Go panic, a fatal runtime error or a goroutine dump.
func Crashed(out []byte) bool {
	return crashed.Match(out)
}

func command(ctx context.Context, dir string, env []string, name string, args ...string) (ran, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir, cmd.Env = dir, env
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	r := ran{stdout: stdout.Bytes(), stderr: stderr.Bytes()}
	var ee *exec.ExitError
	switch {
	case errors.As(err, &ee) && ee.ExitCode() >= 0:
		r.exit = ee.ExitCode()
	case err != nil:
		return r, err
	}
	if Crash(string(r.stderr), r.exit) != "" || crashed.Match(r.stdout) {
		return r, fmt.Errorf("%s crashed: %s", name, bytes.TrimSpace(append(r.stdout, r.stderr...)))
	}
	return r, nil
}

// Env is the environment every side runs in: base, the caller's, with the go command pinned offline to the local toolchain
// and its build settings cleared, then the scenario's own variables.
func Env(base []string, s *Scenario) []string {
	drop := []string{"GOFLAGS", "GOWORK", "GOOS", "GOARCH", "CGO_ENABLED", "GOPROXY", "GOTOOLCHAIN", "GOSUMDB", "GONOSUMDB", "GOPRIVATE", "GOEXPERIMENT"}
	var env []string
	for _, kv := range base {
		k, _, _ := strings.Cut(kv, "=")
		if !slices.Contains(drop, k) {
			env = append(env, kv)
		}
	}
	env = append(env, "GOPROXY=off", "GOTOOLCHAIN=local", "GOSUMDB=off", "GOFLAGS=")
	return append(env, s.Env...)
}

func lines(raw []byte) []string {
	var out []string
	for _, l := range strings.Split(string(raw), "\n") {
		if l = strings.TrimRight(l, "\r"); l != "" {
			out = append(out, l)
		}
	}
	return out
}

var pins = func() peers.Pins {
	p, err := peers.Load()
	if err != nil {
		panic(err)
	}
	return p
}()

// Pinned is a Side.Version that reads the installed peer and fails when it is not the version peers.toml pins.
func Pinned(name string) func(ctx context.Context) (string, error) {
	return func(ctx context.Context) (string, error) { return pins.Verify(ctx, name) }
}

// PinnedEmbedded is Pinned for a tool that runs inside golangci-lint: both golangci-lint and what it embeds must be as peers.toml says.
func PinnedEmbedded(tool string) func(ctx context.Context) (string, error) {
	return func(ctx context.Context) (string, error) {
		v, err := pins.Verify(ctx, "golangci-lint")
		if err != nil {
			return "", err
		}
		e, err := pins.VerifyEmbedded(ctx, tool)
		if err != nil {
			return "", err
		}
		return v + " embedding " + tool + " " + e, nil
	}
}

// Vxlint is the vxlint side: the binary at bin, run with -rules from the scenario (nolint-unused turned on through a
// written .vxlint.yml), -no-config unless it has one, and its args. Each file's parse error is an error line.
func Vxlint(base []string, bin string) Side {
	return Side{
		Name:    "vxlint",
		Version: func(context.Context) (string, error) { return "vxlint (this checkout)", nil },
		Run: func(ctx context.Context, dir string, s *Scenario) (Observation, error) {
			var args []string
			rules := slices.DeleteFunc(slices.Clone(s.Rules), func(r string) bool { return r == "nolint-unused" })
			if len(rules) > 0 {
				args = append(args, "-rules", strings.Join(rules, ","))
			}
			switch {
			case s.Has(".vxlint.yml"), slices.Contains(s.Tags, "read-through"):
			case len(rules) == 0 && len(s.Rules) == 0:
				if err := os.WriteFile(filepath.Join(dir, ".vxlint.yml"), []byte("rules: {}\n"), 0o600); err != nil {
					return Observation{}, err
				}
			case len(rules) < len(s.Rules):
				if err := os.WriteFile(filepath.Join(dir, ".vxlint.yml"), []byte("rules:\n  nolint-unused: error\n"), 0o600); err != nil {
					return Observation{}, err
				}
			default:
				args = append(args, "-no-config")
			}
			if slices.Contains(s.Peers, "vlint") {
				args = append(args, "-uniq-by-line=false")
			}
			args = append(append(args, s.Args...), cmp.Or(s.Target, "."))
			r, err := command(ctx, dir, Env(base, s), bin, args...)
			if err != nil {
				return Observation{}, err
			}
			o := Observation{Lines: lines(r.stdout), Reason: strings.TrimSpace(string(r.stderr))}
			switch r.exit {
			case 0:
				o.Class = Clean
			case 1:
				o.Class = Findings
			case 2, 3, 4:
				o.Class = Errored
			default:
				return o, fmt.Errorf("vxlint exited %d: %s", r.exit, r.stderr)
			}
			for _, l := range lines(r.stderr) {
				if location.MatchString(l) {
					o.Lines = append(o.Lines, "error: "+l)
				}
			}
			return o, nil
		},
	}
}

// GolangciLint is the golangci-lint side: the scenario's .golangci.yml (migrated first when tagged v1-config) or one built
// from its rules' shared settings. A typecheck issue is a finding, split into lines as vxlint prints it; a logged error is the error class.
func GolangciLint(base []string) Side {
	return Side{
		Name:    "golangci-lint",
		Version: Pinned("golangci-lint"),
		Run: func(ctx context.Context, dir string, s *Scenario) (Observation, error) {
			cfg := filepath.Join(dir, ".golangci.yml")
			if slices.Contains(s.Tags, "no-config") {
				cfg = ""
			} else if !s.Has(".golangci.yml") {
				if err := os.WriteFile(cfg, []byte(GolangciConfig(s.Rules)), 0o600); err != nil {
					return Observation{}, err
				}
			}
			env := append(Env(base, s), "GOLANGCI_LINT_CACHE="+golangciCache(dir, s))
			if slices.Contains(s.Tags, "v1-config") {
				r, err := command(ctx, dir, env, "golangci-lint", "migrate", "--skip-validation", "-c", cfg)
				if err != nil {
					return Observation{}, err
				}
				if r.exit != 0 {
					return Observation{}, fmt.Errorf("golangci-lint migrate exited %d: %s", r.exit, r.stderr)
				}
			}
			if slices.Contains(s.Tags, "output-format") {
				return golangciRaw(ctx, dir, env, cfg, s)
			}
			if slices.Contains(s.Tags, "read-through") {
				return golangciText(ctx, dir, env, cfg, s)
			}
			r, err := command(ctx, dir, env, "golangci-lint", append(append([]string{"run", "--allow-parallel-runners", "-c", cfg,
				"--max-issues-per-linter=0", "--max-same-issues=0", "--output.json.path=stdout", "--show-stats=false", "--path-mode=abs"}, golangciArgs(s.Args)...), cmp.Or(s.Target, "./..."))...)
			if err != nil {
				return Observation{}, err
			}
			o := Observation{Reason: strings.TrimSpace(string(r.stderr))}
			var report struct {
				Issues []struct {
					FromLinter, Text string
					Pos              struct {
						Filename     string
						Line, Column int
					}
				}
			}
			out := bytes.TrimSpace(r.stdout)
			if len(out) > 0 {
				if err := json.Unmarshal(out, &report); err != nil {
					return o, fmt.Errorf("golangci-lint output: %w: %s", err, out)
				}
			}
			for _, is := range report.Issues {
				pos := fmt.Sprintf("%s:%d", is.Pos.Filename, is.Pos.Line)
				if is.Pos.Column > 0 {
					pos += fmt.Sprintf(":%d", is.Pos.Column)
				}
				o.Lines = append(o.Lines, strings.Split(pos+": "+scratchDirRE.ReplaceAllString(is.Text, ""), "\n")...)
			}
			switch {
			case r.exit == 0 && !strings.Contains(o.Reason, "level=error"):
				o.Class = Clean
			case r.exit == 1:
				o.Class = Findings
			default:
				o.Class = Errored
			}
			return o, nil
		},
	}
}

var scratchDirRE = regexp.MustCompile(regexp.QuoteMeta(os.TempDir()) + `/vxc-conform-[0-9]+/`)

var sharedFlags = []string{"-new", "-new-from-rev", "-new-from-patch", "-new-from-merge-base", "-whole-files", "-timeout"}

func configArg(cfg string) []string {
	if cfg == "" {
		return []string{"--no-config"}
	}
	return []string{"-c", cfg}
}

func golangciText(ctx context.Context, dir string, env []string, cfg string, s *Scenario) (Observation, error) {
	args := append([]string{"run", "--allow-parallel-runners"}, configArg(cfg)...)
	args = append(args, "--max-issues-per-linter=0", "--max-same-issues=0", "--output.text.path=stdout")
	r, err := command(ctx, dir, env, "golangci-lint", append(append(args, golangciArgs(s.Args)...), cmp.Or(s.Target, "./..."))...)
	if err != nil {
		return Observation{}, err
	}
	o := Observation{Lines: lines(r.stdout), Reason: strings.TrimSpace(string(r.stderr))}
	switch {
	case r.exit == 0 && !strings.Contains(o.Reason, "level=error"):
		o.Class = Clean
	case r.exit == 1 && !strings.Contains(o.Reason, "level=error"):
		o.Class = Findings
	default:
		o.Class = Errored
	}
	return o, nil
}

func golangciRaw(ctx context.Context, dir string, env []string, cfg string, s *Scenario) (Observation, error) {
	r, err := command(ctx, dir, env, "golangci-lint", append(append([]string{"run", "--allow-parallel-runners", "-c", cfg}, golangciArgs(s.Args)...), cmp.Or(s.Target, "./..."))...)
	if err != nil {
		return Observation{}, err
	}
	o := Observation{Lines: lines(r.stdout), Reason: strings.TrimSpace(string(r.stderr))}
	switch {
	case r.exit == 0 && !strings.Contains(o.Reason, "level=error"):
		o.Class = Clean
	case r.exit == 1 && !strings.Contains(o.Reason, "level=error"):
		o.Class = Findings
	default:
		o.Class = Errored
	}
	return o, nil
}

func golangciArgs(args []string) []string {
	var out []string
	for _, a := range args {
		name, _, _ := strings.Cut(a, "=")
		if slices.Contains(sharedFlags, name) {
			out = append(out, "-"+a)
		}
	}
	return out
}

func golangciCache(dir string, s *Scenario) string {
	if len(s.UnreadableFiles) > 0 {
		return filepath.Join(dir, ".golangci-lint-cache")
	}
	h := sha256.Sum256([]byte(strings.Join(s.Env, "\x00")))
	return filepath.Join(os.TempDir(), "vxc-conform-golangci-"+hex.EncodeToString(h[:8]))
}

// Vlint is the vlint side: one flag per rule ported from it. Exit 3 is findings; of its load errors, the first one
// of each file is kept, which is the one go/parser and vxlint report.
func Vlint(base []string) Side {
	return Side{
		Name:    "vlint",
		Version: Pinned("vlint"),
		Run: func(ctx context.Context, dir string, s *Scenario) (Observation, error) {
			var args []string
			for _, r := range s.Rules {
				if !slices.Contains(VlintRules, r) {
					return Observation{}, fmt.Errorf("rule %s has no vlint analyzer", r)
				}
				args = append(args, "-"+strings.ReplaceAll(r, "-", ""))
			}
			r, err := command(ctx, dir, Env(base, s), "vlint", append(args, "./...")...)
			if err != nil {
				return Observation{}, err
			}
			o := Observation{Reason: strings.TrimSpace(string(r.stderr))}
			seen := map[string]bool{}
			for _, l := range lines(append(r.stdout, r.stderr...)) {
				m := location.FindStringSubmatch(l)
				switch {
				case m == nil:
				case r.exit == 3:
					o.Lines = append(o.Lines, strings.TrimPrefix(l, "./"))
				case !seen[m[1]] && !strings.HasPrefix(m[4], "syntax error"):
					seen[m[1]] = true
					o.Lines = append(o.Lines, "error: "+l)
				}
			}
			switch r.exit {
			case 0:
				o.Class = Clean
			case 3:
				o.Class = Findings
			default:
				o.Class = Errored
			}
			return o, nil
		},
	}
}

// GolangciConfig is the shared Versatile golangci-lint config for the linters the rules port: vxlint's exclusions
// (generated files; forbidigo in app/, cmd/, main.go) and golangci-lint's default of one issue per line, as vxlint reports.
func GolangciConfig(rules []string) string {
	var enable []string
	var settings strings.Builder
	for _, r := range rules {
		if l, ok := Linters[r]; ok {
			enable = append(enable, l)
			settings.WriteString(golangciSettings[l])
		}
	}
	return fmt.Sprintf(`version: "2"
linters:
  default: none
  enable: [%s]
  settings:
%s  exclusions:
    generated: strict
    rules:
      - path: '(^|/)(app|cmd)/'
        linters: [forbidigo]
      - path: '(^|/)main\.go$'
        linters: [forbidigo]
issues:
  max-issues-per-linter: 0
  max-same-issues: 0
`, strings.Join(enable, ", "), settings.String())
}

var golangciSettings = map[string]string{
	"gochecknoinits": "",
	"nolintlint":     "",
	"forbidigo": `    forbidigo:
      analyze-types: true
      forbid:
        - pattern: '^fmt\.Print.*$'
          msg: write through an injected writer or logger
        - pattern: '^context\.(Background|TODO)$'
          msg: inherit the caller context
`,
	"depguard": `    depguard:
      rules:
        no-mocks:
          files: ["**/*_test.go"]
          deny:
            - pkg: github.com/golang/mock
              desc: write a hand fake
            - pkg: go.uber.org/mock
              desc: write a hand fake
            - pkg: github.com/stretchr/testify/mock
              desc: write a hand fake
        one-logger:
          files: ["!**/cmd/**"]
          deny:
            - pkg: log$
              desc: use log/slog
            - pkg: go.uber.org/zap
              desc: use log/slog
            - pkg: github.com/sirupsen/logrus
              desc: use log/slog
            - pkg: github.com/rs/zerolog
              desc: use log/slog
`,
}

// Revive is revive 1.17.1 with the scenario's revive.toml, read as revive reads it with -config. Its findings are printed as the
// hosted revive prints them, file:line:col: rule: message, one per line as vxlint's default uniq-by-line keeps them.
func Revive(base []string) Side {
	return Side{
		Name:    "revive",
		Version: Pinned("revive"),
		Run: func(ctx context.Context, dir string, s *Scenario) (Observation, error) {
			args := []string{"-formatter", "json"}
			if s.Has("revive.toml") {
				args = append(args, "-config", "revive.toml")
			}
			bin, err := reviveBinary(ctx)
			if err != nil {
				return Observation{}, err
			}
			r, err := command(ctx, dir, Env(base, s), bin, append(args, "./...")...)
			if err != nil {
				return Observation{}, err
			}
			var failures []struct {
				Failure, RuleName string
				Position          struct {
					Start struct {
						Filename     string
						Line, Column int
					}
				}
			}
			if err := json.Unmarshal(r.stdout, &failures); err != nil {
				return Observation{}, fmt.Errorf("revive output: %w: %s", err, r.stdout)
			}
			o := Observation{Class: Clean}
			seen := map[string]bool{}
			for _, f := range failures {
				file := strings.TrimPrefix(filepath.Clean(f.Position.Start.Filename), "./")
				at := f.Position.Start
				if seen[fmt.Sprintf("%s:%d", file, at.Line)] {
					continue
				}
				seen[fmt.Sprintf("%s:%d", file, at.Line)] = true
				if at.Column == 0 {
					o.Lines = append(o.Lines, fmt.Sprintf("%s:%d: %s: %s", file, at.Line, f.RuleName, f.Failure))
					continue
				}
				o.Lines = append(o.Lines, fmt.Sprintf("%s:%d:%d: %s: %s", file, at.Line, at.Column, f.RuleName, f.Failure))
			}
			if len(o.Lines) > 0 {
				o.Class = Findings
			}
			return o, nil
		},
	}
}

func reviveBinary(ctx context.Context) (string, error) {
	out, err := exec.CommandContext(ctx, "mise", "which", "revive").Output()
	if err != nil {
		return "", fmt.Errorf("mise which revive: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}
