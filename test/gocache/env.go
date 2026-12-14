package gocache

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
)

var archKeys = map[string]string{
	"arm": "GOARM", "arm64": "GOARM64", "386": "GO386", "amd64": "GOAMD64", "mips": "GOMIPS", "mipsle": "GOMIPS",
	"mips64": "GOMIPS64", "mips64le": "GOMIPS64", "ppc64": "GOPPC64", "ppc64le": "GOPPC64", "riscv64": "GORISCV64", "wasm": "GOWASM",
}

// LoadEnv reads the toolchain facts that enter every compile action ID and returns them with the GOCACHE directory.
func LoadEnv(ctx context.Context, dir string, environ []string) (Env, string, error) {
	cmd := exec.CommandContext(ctx, "go", "env", "-json")
	cmd.Dir, cmd.Env = dir, environ
	out, err := cmd.Output()
	if err != nil {
		return Env{}, "", fmt.Errorf("go env: %w", err)
	}
	var ge map[string]string
	if err := json.Unmarshal(out, &ge); err != nil {
		return Env{}, "", err
	}
	env := Env{
		GoVersion: ge["GOVERSION"], Goos: ge["GOOS"], Goarch: ge["GOARCH"], GoExperiment: ge["GOEXPERIMENT"],
		Magic: map[string]string{},
	}
	if k, ok := archKeys[env.Goarch]; ok {
		env.ArchKey, env.ArchVal = k, ge[k]
	}
	for _, k := range []string{"GOCLOBBERDEADHASH", "GOSSAFUNC", "GOSSADIR", "GOCOMPILEDEBUG"} {
		env.Magic[k] = lookupEnv(environ, k)
	}
	tools := ge["GOTOOLDIR"]
	if env.CompileID, err = toolID(ctx, filepath.Join(tools, "compile"), "compile"); err != nil {
		return Env{}, "", err
	}
	if env.AsmID, err = toolID(ctx, filepath.Join(tools, "asm"), "asm"); err != nil {
		return Env{}, "", err
	}
	if ge["CGO_ENABLED"] == "1" {
		if env.Cgo, err = newCgoEnv(ctx, tools, ge, environ); err != nil {
			return Env{}, "", err
		}
	}
	return env, ge["GOCACHE"], nil
}

func toolID(ctx context.Context, path, name string) (string, error) {
	var stdout bytes.Buffer
	cmd := exec.CommandContext(ctx, path, "-V=full")
	cmd.Stdout = &stdout
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("%s -V=full: %w", name, err)
	}
	line := stdout.String()
	f := strings.Fields(line)
	if len(f) < 3 || f[0] != name || f[1] != "version" {
		return "", fmt.Errorf("%s -V=full: unexpected output %q", name, line)
	}
	if strings.Contains(f[2], "devel") {
		if !strings.HasPrefix(f[len(f)-1], "buildID=") {
			return "", fmt.Errorf("%s -V=full: no build id in %q", name, line)
		}
		return contentID(f[len(f)-1]), nil
	}
	return strings.TrimSpace(line), nil
}

func lookupEnv(environ []string, key string) string {
	for i := len(environ) - 1; i >= 0; i-- {
		if v, ok := strings.CutPrefix(environ[i], key+"="); ok {
			return v
		}
	}
	return ""
}
