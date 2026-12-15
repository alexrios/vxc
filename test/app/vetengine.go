package app

import (
	"context"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/vxc/kit/cache"
)

const vetProtocol = 2

const vetFormat = "1"

var vxlintClock = time.Now

const vxlintInstall = "go install github.com/versatile-sh/vxc/lint/cmd/vxlint@latest"

func (o *options) resolveVetEngine(ctx context.Context, stderr io.Writer) error {
	if o.vetEngine == "auto" {
		o.vetEngine = "go"
		if o.vet == "off" {
			return nil
		}
		if exe, err := locateVxlint(o.env); err == nil {
			if id, err := o.checkVxlintProtocol(ctx, exe); err != nil {
				fmt.Fprintf(stderr, "vxtest: %v; the go vet engine runs instead\n", err)
			} else {
				o.vetEngine, o.vxlintExe, o.vxlintID = "vxlint", exe, id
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
	id, err := o.checkVxlintProtocol(ctx, exe)
	if err != nil {
		return fmt.Errorf("-vet-engine vxlint: %w", err)
	}
	o.vxlintExe, o.vxlintID = exe, id
	return nil
}

func (o options) vetIdentity() string {
	engine := "go"
	if o.vxlintExe != "" {
		engine = "vxlint " + o.vxlintID
	}
	return strings.Join([]string{vetFormat, vetBuild(o.build), engine}, " ")
}

func vetBuild(build string) string {
	switch build {
	case "scheduled", "native:deps":
		return "deps"
	}
	return build
}

func (o options) checkVxlintProtocol(ctx context.Context, exe string) (id string, err error) {
	remember := func([]byte, time.Time) error { return nil }
	if o.cache != "" {
		sum := cache.Sum([]byte(exe))
		var known []byte
		var ok bool
		if known, ok, remember = cache.Recall(filepath.Join(o.cache, "vxlint-id", hex.EncodeToString(sum[:])), exe); ok {
			if id, _, ok := parseVxlintReply(known); ok {
				return id, nil
			}
			remember = func([]byte, time.Time) error { return nil }
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	out, _ := exec.CommandContext(ctx, exe, "-vet-protocol").Output()
	id, self, ok := parseVxlintReply(out)
	if !ok {
		protocol, _, _ := strings.Cut(strings.TrimSpace(string(out)), " ")
		return "", fmt.Errorf("%s is not the vxlint of this vxtest (%s, vet protocol %d, but it reports %s): reinstall it with `%s`", exe, vxtestVersion(), vetProtocol, vxlintIdentity(ctx, exe, protocol), vxlintInstall)
	}
	if sameFile(exe, self) {
		_ = remember(out, vxlintClock())
	}
	return id, nil
}

func parseVxlintReply(out []byte) (id, self string, ok bool) {
	protocol, rest, _ := strings.Cut(strings.TrimSpace(string(out)), " ")
	id, self, _ = strings.Cut(rest, " ")
	n, err := strconv.Atoi(protocol)
	return id, self, err == nil && n == vetProtocol && id != ""
}

func sameFile(a, b string) bool {
	x, xerr := os.Stat(a)
	y, yerr := os.Stat(b)
	return xerr == nil && yerr == nil && os.SameFile(x, y)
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
