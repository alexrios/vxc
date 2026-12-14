//go:build linux

package mutate

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"github.com/versatile-sh/vxc/audit/internal/hostenv"
	"golang.org/x/sys/unix"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
)

const (
	envRoot                                                          = "VXAUDIT_SANDBOX_ROOT"
	envScratch                                                       = "VXAUDIT_SANDBOX_SCRATCH"
	envPath                                                          = "VXAUDIT_SANDBOX_PATH"
	envDir                                                           = "VXAUDIT_SANDBOX_DIR"
	capChown, capDacOverride, capDacReadSearch, capFowner, capFsetid = 0, 1, 2, 3, 4
	capSysAdmin, capMknod, capSetfcap                                = 21, 27, 31
	prCapAmbient                                                     = 47
	prCapAmbientClearAll                                             = 4
)

func init() {
	if os.Getenv(envRoot) != "" {
		sandboxHelper()
	}
}

func sandboxHelper() {
	runtime.LockOSThread()
	fail := func(step string, err error) {
		fmt.Fprintf(os.Stderr, "vxaudit-sandbox: %s: %v\n", step, err)
		os.Exit(sandboxExit)
	}
	root, scratch, path, dir := os.Getenv(envRoot), os.Getenv(envScratch), os.Getenv(envPath), os.Getenv(envDir)
	if strings.ContainsAny(root, ",:\\") {
		fail("root", errors.New("path contains a comma, colon or backslash"))
	}
	if err := syscall.Mount("", "/", "", syscall.MS_REC|syscall.MS_PRIVATE, ""); err != nil {
		fail("make mounts private", err)
	}
	if err := syscall.Mount("vxaudit", scratch, "tmpfs", 0, "size=2g,mode=0700"); err != nil {
		fail("mount tmpfs", err)
	}
	upper, work := filepath.Join(scratch, "upper"), filepath.Join(scratch, "work")
	for _, d := range []string{upper, work} {
		if err := os.Mkdir(d, 0o700); err != nil {
			fail("mkdir", err)
		}
	}
	opts := "lowerdir=" + root + ",upperdir=" + upper + ",workdir=" + work
	if err := syscall.Mount("vxaudit", root, "overlay", 0, opts); err != nil {
		fail("mount overlay", err)
	}
	if path == "" {
		os.Exit(0)
	}
	if err := os.Chdir(dir); err != nil {
		fail("chdir", err)
	}
	if _, _, e := syscall.RawSyscall6(syscall.SYS_PRCTL, prCapAmbient, prCapAmbientClearAll, 0, 0, 0, 0); e != 0 {
		fail("drop capabilities", e)
	}
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "VXAUDIT_SANDBOX_") {
			env = append(env, kv)
		}
	}
	fail("exec", unix.Exec(path, os.Args, env))
}

func sandboxAttr(attr *syscall.SysProcAttr) *syscall.SysProcAttr {
	if attr == nil {
		attr = &syscall.SysProcAttr{}
	}
	uid, gid := os.Getuid(), os.Getgid()
	attr.Cloneflags |= syscall.CLONE_NEWUSER | syscall.CLONE_NEWNS
	attr.UidMappings = []syscall.SysProcIDMap{{ContainerID: uid, HostID: uid, Size: 1}}
	attr.GidMappings = []syscall.SysProcIDMap{{ContainerID: gid, HostID: gid, Size: 1}}
	attr.GidMappingsEnableSetgroups = false
	attr.AmbientCaps = []uintptr{capChown, capDacOverride, capDacReadSearch, capFowner, capFsetid, capSysAdmin, capMknod, capSetfcap}
	return attr
}

func wrapSandbox(cmd *exec.Cmd, dir string) (func(), error) {
	exe, err := os.Executable()
	if err != nil {
		return func() {}, err
	}
	scratch, err := os.MkdirTemp("", "vxaudit-sandbox-")
	if err != nil {
		return func() {}, err
	}
	path := cmd.Path
	cmd.Env = append(append([]string(nil), cmd.Env...),
		envRoot+"="+moduleRoot(dir), envScratch+"="+scratch, envPath+"="+path, envDir+"="+dir)
	cmd.Path = exe
	cmd.SysProcAttr = sandboxAttr(cmd.SysProcAttr)
	return func() { os.Remove(scratch) }, nil
}

func probeSandbox(ctx context.Context, root string) error {
	dir := moduleRoot(root)
	cmd := exec.CommandContext(ctx, os.Args[0])
	cmd.Dir = dir
	cmd.Env = hostenv.From(ctx).List()
	var buf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &buf, &buf
	cleanup, err := wrapSandbox(cmd, dir)
	if err != nil {
		return err
	}
	defer cleanup()
	for i, kv := range cmd.Env {
		if strings.HasPrefix(kv, envPath+"=") {
			cmd.Env[i] = envPath + "="
		}
	}
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(buf.String())
		if msg == "" {
			msg = err.Error()
		}
		return errors.New(msg)
	}
	return nil
}
