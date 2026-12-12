//go:build !unix

package app

import "os/exec"

func ownGroup(*exec.Cmd) bool { return false }
