package app

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const vetProtocol = 1

const vxlintInstall = "go install github.com/versatile-sh/vxc/lint/cmd/vxlint@latest"

func (o *options) resolveVetEngine(ctx context.Context, stderr io.Writer) error {
	if o.vetEngine == "auto" {
		o.vetEngine = "go"
		if o.vet == "off" {
			return nil
		}
		if exe, err := locateVxlint(o.env); err == nil {
			if err := checkVxlintProtocol(ctx, exe); err != nil {
				fmt.Fprintf(stderr, "vxtest: %v; the go vet engine runs instead\n", err)
			} else {
				o.vetEngine, o.vxlintExe = "vxlint", exe
			}
		}
		return nil
	}
	if o.vetEngine != "vxlint" || o.vet == "off" {
		return nil
	}
	exe, err := locateVxlint(o.env)
	if err != nil {
		return err
	}
	if err := checkVxlintProtocol(ctx, exe); err != nil {
		return fmt.Errorf("-vet-engine vxlint: %w", err)
	}
	o.vxlintExe = exe
	return nil
}

func checkVxlintProtocol(ctx context.Context, exe string) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	out, _ := exec.CommandContext(ctx, exe, "-vet-protocol").Output()
	if n, err := strconv.Atoi(strings.TrimSpace(string(out))); err == nil && n == vetProtocol {
		return nil
	}
	return fmt.Errorf("%s is not the vxlint of this vxtest (%s, vet protocol %d, but it reports %s): reinstall it with `%s`", exe, vxtestVersion(), vetProtocol, vxlintIdentity(ctx, exe, string(out)), vxlintInstall)
}

func vxtestVersion() string { return "vxtest " + buildVersion() }

func vxlintIdentity(ctx context.Context, exe, protocol string) string {
	version, _ := exec.CommandContext(ctx, exe, "--version").Output()
	v := strings.TrimSpace(string(version))
	if v == "" {
		v = "no version"
	}
	if p := strings.TrimSpace(protocol); p != "" && len(p) < 8 {
		return v + ", vet protocol " + p
	}
	return v + ", no vet protocol"
}

func locateVxlint(env environment) (string, error) {
	if p := env.get("VXTEST_VXLINT"); p != "" {
		if _, err := os.Stat(p); err != nil {
			return "", fmt.Errorf("-vet-engine vxlint: VXTEST_VXLINT %q: %w", p, err)
		}
		return p, nil
	}
	if self, err := os.Executable(); err == nil {
		if p := filepath.Join(filepath.Dir(self), "vxlint"); fileExists(p) {
			return p, nil
		}
	}
	if p, err := exec.LookPath("vxlint"); err == nil {
		return p, nil
	}
	return "", fmt.Errorf("-vet-engine vxlint needs the vxlint binary, found neither next to vxtest, on PATH nor in VXTEST_VXLINT: install it with `%s`, or use -vet-engine go", vxlintInstall)
}
