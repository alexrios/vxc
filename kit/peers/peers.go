// Package peers pins the versions of the tools vxc is compared with and checks the installed ones against the pins.
package peers

import (
	"bufio"
	"context"
	"debug/buildinfo"
	_ "embed"
	"fmt"
	"maps"
	"os/exec"
	"runtime/debug"
	"slices"
	"strings"
)

//go:embed peers.toml
var manifest string

// Pins holds the pinned version of every peer and of what the pinned golangci-lint embeds.
type Pins struct {
	Peers    map[string]string
	Embedded map[string]string
}

// Load parses the embedded manifest.
func Load() (Pins, error) {
	p := Pins{Peers: map[string]string{}, Embedded: map[string]string{}}
	table := p.Peers
	sc := bufio.NewScanner(strings.NewReader(manifest))
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		switch {
		case line == "" || strings.HasPrefix(line, "#"):
		case line == "[peers]":
			table = p.Peers
		case line == "[embedded]":
			table = p.Embedded
		default:
			k, v, ok := strings.Cut(line, "=")
			v = strings.Trim(strings.TrimSpace(v), `"`)
			if !ok || v == "" {
				return Pins{}, fmt.Errorf("peers.toml:%d: not name = \"version\"", n)
			}
			table[strings.TrimSpace(k)] = v
		}
	}
	return p, sc.Err()
}

// Stamp is the pins of the named peers as one sorted "name=version" list, the string the result rows record.
func (p Pins) Stamp(names ...string) string {
	if len(names) == 0 {
		for n := range p.Peers {
			names = append(names, n)
		}
	}
	slices.Sort(names)
	parts := make([]string, 0, len(names))
	for _, n := range names {
		parts = append(parts, n+"="+p.Peers[n])
	}
	return strings.Join(parts, " ")
}

func same(a, b string) bool { return strings.TrimPrefix(a, "v") == strings.TrimPrefix(b, "v") }

// Verify runs the installed peer, reads its version and fails when it is not the pinned one.
func (p Pins) Verify(ctx context.Context, name string) (string, error) {
	want, ok := p.Peers[name]
	if !ok {
		return "", fmt.Errorf("peer %s is not in peers.toml", name)
	}
	got, err := Installed(ctx, name)
	if err != nil {
		return "", err
	}
	if !same(got, want) {
		return got, fmt.Errorf("%s is %s, peers.toml pins %s", name, got, want)
	}
	return got, nil
}

// VerifyEmbedded fails when the golangci-lint binary embeds a different version of the named tool than the manifest records.
func (p Pins) VerifyEmbedded(ctx context.Context, name string) (string, error) {
	want, ok := p.Embedded[name]
	if !ok {
		return "", fmt.Errorf("embedded %s is not in peers.toml", name)
	}
	got, err := moduleOf(ctx, "golangci-lint", embeddedModules[name])
	if err != nil {
		return "", err
	}
	if !same(got, want) {
		return got, fmt.Errorf("golangci-lint embeds %s %s, peers.toml records %s", name, got, want)
	}
	return got, nil
}

var modules = map[string]string{
	"gofumpt":     "mvdan.cc/gofumpt",
	"goimports":   "golang.org/x/tools",
	"gci":         "github.com/daixiang0/gci",
	"golines":     "github.com/golangci/golines",
	"staticcheck": "honnef.co/go/tools",
	"forbidigo":   "github.com/ashanbrown/forbidigo/v2",
	"gotestsum":   "gotest.tools/gotestsum",
	"vlint":       "github.com/versatile-sh/go-lint",
}

var embeddedModules = map[string]string{
	"gofumpt":     "mvdan.cc/gofumpt",
	"goimports":   "golang.org/x/tools",
	"gci":         "github.com/daixiang0/gci",
	"golines":     "github.com/golangci/golines",
	"swaggo":      "github.com/golangci/swaggoswag",
	"revive":      "github.com/mgechev/revive",
	"staticcheck": "honnef.co/go/tools",
}

// Installed reports the version of the peer found on PATH: go from the toolchain, golangci-lint and revive from their version flags, the others from the module their binary was built from.
func Installed(ctx context.Context, name string) (string, error) {
	switch name {
	case "go":
		out, err := output(exec.CommandContext(ctx, "go", "env", "GOVERSION"))
		return strings.TrimPrefix(out, "go"), err
	case "golangci-lint":
		return output(exec.CommandContext(ctx, "golangci-lint", "version", "--short"))
	case "revive":
		out, err := output(exec.CommandContext(ctx, "revive", "-version"))
		f := strings.Fields(out)
		if err != nil || len(f) == 0 {
			return "", err
		}
		return f[len(f)-1], nil
	}
	mod, ok := modules[name]
	if !ok {
		return "", fmt.Errorf("no way to read the version of %s", name)
	}
	return moduleOf(ctx, name, mod)
}

func moduleOf(ctx context.Context, binary, module string) (string, error) {
	path, err := exec.LookPath(binary)
	if err != nil {
		return "", err
	}
	info, err := buildinfo.ReadFile(path)
	if err != nil {
		resolved, werr := output(exec.CommandContext(ctx, "mise", "which", binary))
		if werr != nil {
			return "", err
		}
		if info, err = buildinfo.ReadFile(resolved); err != nil {
			return "", err
		}
	}
	for _, m := range append([]*debug.Module{&info.Main}, info.Deps...) {
		if m.Path == module {
			return m.Version, nil
		}
	}
	return "", fmt.Errorf("%s does not embed %s", binary, module)
}

func output(cmd *exec.Cmd) (string, error) {
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("%s: %w", strings.Join(cmd.Args, " "), err)
	}
	return strings.TrimSpace(string(out)), nil
}

// VerifyInstalled verifies every peer found on PATH and returns one error per peer whose version is not its pin; a peer that is not installed is left to the test that needs it.
func (p Pins) VerifyInstalled(ctx context.Context) []error {
	var bad []error
	for _, name := range slices.Sorted(maps.Keys(p.Peers)) {
		if _, err := exec.LookPath(name); err != nil {
			continue
		}
		if _, err := p.Verify(ctx, name); err != nil {
			bad = append(bad, err)
		}
	}
	return bad
}
