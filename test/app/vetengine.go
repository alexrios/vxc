package app

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

const vxlintInstall = "go install github.com/versatile-sh/vxc/lint/cmd/vxlint@latest"

func (o *options) resolveVetEngine() error {
	if o.vetEngine != "vxlint" || o.vet == "off" {
		return nil
	}
	if o.build != "native" {
		return errors.New("-vet-engine vxlint needs -build native: with -build go the vet runs inside go test -c")
	}
	exe, err := locateVxlint(o.env)
	if err != nil {
		return err
	}
	o.vxlintExe = exe
	return nil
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
