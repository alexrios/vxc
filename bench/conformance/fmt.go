package conformance

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/tools/txtar"
)

// FmtPeers are the formatters vxfmt is compared with, each with the vxfmt flags that select the same formatting.
var FmtPeers = map[string][]string{
	"gofmt":              {"-no-config", "-enable", "gofmt", "-s=false"},
	"gofmt-s":            {"-no-config", "-s"},
	"gofumpt":            {"-no-config", "-enable", "gofumpt"},
	"goimports":          {"-no-config", "-enable", "goimports"},
	"goimports-embedded": {"-no-config", "-enable", "goimports"},
	"golines":            {"-config", ".conform-golines.yml"},
	"swaggo":             {"-config", ".conform-swaggo.yml"},
	"golangci-fmt":       {},
}

const (
	onlyGolines       = "enable: [golines]\n"
	golangciGoimports = "version: \"2\"\nformatters:\n  enable: [goimports]\n"
	golangciLines     = "version: \"2\"\nformatters:\n  enable: [golines]\n"
	onlySwaggo        = "enable: [swaggo]\n"
	golangciSwaggo    = "version: \"2\"\nformatters:\n  enable: [swaggo]\n"
)

func goFiles(s *Scenario) []string {
	var out []string
	for _, f := range s.Files {
		if strings.HasSuffix(f.Name, ".go") {
			out = append(out, f.Name)
		}
	}
	return out
}

type filter func(file string) (ran, error)

func formatted(ctx context.Context, dir string, env []string, s *Scenario, name string, args ...string) (Observation, map[string][]byte, error) {
	return formattedWith(s, func(f string) (ran, error) { return command(ctx, dir, env, name, append(args, f)...) })
}

func formatInPlace(ctx context.Context, dir string, env []string, bin string, args ...string) filter {
	return func(f string) (ran, error) {
		r, err := command(ctx, dir, env, bin, append(args, f)...)
		if err != nil || r.exit != 0 {
			return r, err
		}
		root, err := os.OpenRoot(dir)
		if err != nil {
			return r, err
		}
		defer root.Close()
		r.stdout, err = root.ReadFile(f)
		return r, err
	}
}

func formattedWith(s *Scenario, run filter) (Observation, map[string][]byte, error) {
	o := Observation{Class: Clean}
	outs := map[string][]byte{}
	for _, f := range goFiles(s) {
		r, err := run(f)
		if err != nil {
			return o, nil, err
		}
		o.Reason += string(r.stderr)
		if r.exit != 0 {
			o.Class = Errored
			for _, l := range lines(r.stderr) {
				if location.MatchString(l) {
					o.Lines = append(o.Lines, "error: "+l)
				}
			}
			continue
		}
		outs[f] = r.stdout
		if o.Class == Clean && !bytes.Equal(r.stdout, input(s, f)) {
			o.Class = Findings
		}
		for i, l := range strings.Split(string(r.stdout), "\n") {
			o.Lines = append(o.Lines, fmt.Sprintf("%s:%04d %q", f, i+1, l))
		}
	}
	return o, outs, nil
}

func input(s *Scenario, name string) []byte {
	for _, f := range s.Files {
		if f.Name == name {
			return s.expand(f.Data)
		}
	}
	return nil
}

const unstablePeer = "unstable-peer"

// Vxfmt is the vxfmt side: the binary at bin on each Go file, with the flags of the scenario's one peer.
// Every output must be stable under a second format, unless the scenario is tagged unstable-peer.
func Vxfmt(base []string, bin string) Side {
	return Side{
		Name:    "vxfmt",
		Version: func(context.Context) (string, error) { return "vxfmt (this checkout)", nil },
		Run: func(ctx context.Context, dir string, s *Scenario) (Observation, error) {
			args, ok := FmtPeers[s.Peers[0]]
			if len(s.Peers) != 1 || !ok {
				return Observation{}, fmt.Errorf("vxfmt runs against one formatter peer, got %v", s.Peers)
			}
			if err := os.WriteFile(filepath.Join(dir, ".conform-golines.yml"), []byte(onlyGolines), 0o600); err != nil {
				return Observation{}, err
			}
			if err := os.WriteFile(filepath.Join(dir, ".conform-swaggo.yml"), []byte(onlySwaggo), 0o600); err != nil {
				return Observation{}, err
			}
			env := append(Env(base, s), "VXFMT_CACHE="+filepath.Join(dir, ".conform-cache"), "XDG_CACHE_HOME="+filepath.Join(dir, ".conform-cache"))
			args = append([]string{"-no-cache", "-w"}, args...)
			run := formatInPlace(ctx, dir, env, bin, args...)
			o, outs, err := formattedWith(s, run)
			if err != nil {
				return o, err
			}
			for f, out := range outs {
				if slices.Contains(s.Tags, unstablePeer) {
					continue
				}
				r, err := run(f)
				if err != nil {
					return o, err
				}
				if r.exit != 0 || !bytes.Equal(r.stdout, out) {
					return o, fmt.Errorf("vxfmt is not idempotent on %s with %v", f, args)
				}
			}
			return o, nil
		},
	}
}

// Formatter is a formatter peer: name runs with args on each Go file; version reads the installed tool and fails when it is not the pinned one.
func Formatter(base []string, peer, name string, version func(ctx context.Context) (string, error), args ...string) Side {
	return Side{
		Name:    peer,
		Version: version,
		Run: func(ctx context.Context, dir string, s *Scenario) (Observation, error) {
			o, _, err := formatted(ctx, dir, Env(base, s), s, name, args...)
			return o, err
		},
	}
}

// GolangciFmt is golangci-lint fmt with one formatter enabled, as a peer called peer: it rewrites each file in place, and the file is the output.
func GolangciFmt(base []string, peer, config string, version func(ctx context.Context) (string, error)) Side {
	return Side{
		Name:    peer,
		Version: version,
		Run: func(ctx context.Context, dir string, s *Scenario) (Observation, error) {
			cfg := filepath.Join(dir, ".conform-golangci.yml")
			if err := os.WriteFile(cfg, []byte(config), 0o600); err != nil {
				return Observation{}, err
			}
			env := append(Env(base, s), "GOLANGCI_LINT_CACHE="+golangciCache(dir, s))
			o, _, err := formattedWith(s, formatInPlace(ctx, dir, env, "golangci-lint", "fmt", "-c", cfg))
			return o, err
		},
	}
}

// GolangciFmtFolder is golangci-lint fmt with the configuration its own folder search finds, as a peer called peer: the scenario's
// .golangci.yml is the only configuration, so the peer and vxfmt with no flags read the same settings.
func GolangciFmtFolder(base []string, peer string, version func(ctx context.Context) (string, error)) Side {
	return Side{
		Name:    peer,
		Version: version,
		Run: func(ctx context.Context, dir string, s *Scenario) (Observation, error) {
			env := append(Env(base, s), "GOLANGCI_LINT_CACHE="+golangciCache(dir, s))
			o, _, err := formattedWith(s, formatInPlace(ctx, dir, env, "golangci-lint", "fmt"))
			return o, err
		},
	}
}

func noFinalNewline(files []txtar.File, names []string) {
	for i, f := range files {
		for _, n := range names {
			if f.Name == n {
				files[i].Data = []byte(strings.TrimSuffix(string(f.Data), "\n"))
			}
		}
	}
}
