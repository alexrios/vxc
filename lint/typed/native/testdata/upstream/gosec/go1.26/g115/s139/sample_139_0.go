package main

import (
	"os"
	"syscall"
)

// issue 1635: uintptr -> int for file descriptors is safe
func issue1635FdToInt(f *os.File) int {
	return int(f.Fd())
}

func issue1635SyscallFlock(f *os.File) error {
	return syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
}
