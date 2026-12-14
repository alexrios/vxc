//go:build !linux

package mutate

import (
	"context"
	"errors"
	"os/exec"
)

func probeSandbox(context.Context, string) error {
	return errors.New("the mutant sandbox needs Linux user namespaces")
}

func wrapSandbox(*exec.Cmd, string) (func(), error) {
	return func() {}, errors.New("the mutant sandbox needs Linux user namespaces")
}
