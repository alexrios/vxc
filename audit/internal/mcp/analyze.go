package mcp

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"strconv"
)

var executable = os.Executable

func analyze(raw json.RawMessage) toolResult {
	var a struct {
		Patterns []string `json:"patterns"`
		Dir      string   `json:"dir"`
		Mutate   bool     `json:"mutate"`
		Prune    bool     `json:"prune"`
		Since    string   `json:"since"`
		Oracle   int      `json:"oracle"`
	}
	if err := decodeArgs(raw, &a); err != nil {
		return failed("invalid arguments: %v", err)
	}
	exe, err := executable()
	if err != nil {
		return failed("locate vxaudit: %v", err)
	}
	args := []string{"-format", "ai"}
	if a.Mutate {
		args = append(args, "-mutate")
	}
	if a.Prune {
		args = append(args, "-prune")
	}
	if a.Since != "" {
		args = append(args, "-since", a.Since)
	}
	if a.Oracle > 0 {
		args = append(args, "-oracle", strconv.Itoa(a.Oracle))
	}
	args = append(args, a.Patterns...)
	return runBinary(exe, a.Dir, args)
}

func runBinary(exe, dir string, args []string) toolResult {
	cmd := exec.Command(exe, args...)
	cmd.Dir = dir
	var out, errBuf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errBuf
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil, errors.As(err, &exit) && exit.ExitCode() == 1:
		return text(out.String())
	case errors.As(err, &exit):
		return failed("vxaudit exited %d: %s%s", exit.ExitCode(), errBuf.String(), out.String())
	}
	return failed("run vxaudit: %v", err)
}
