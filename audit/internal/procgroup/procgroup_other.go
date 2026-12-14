//go:build !unix

package procgroup

import "os/exec"

func isolate(*exec.Cmd) {}
