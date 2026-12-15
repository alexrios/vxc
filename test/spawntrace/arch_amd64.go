//go:build linux && amd64

package spawntrace

import "golang.org/x/sys/unix"

const auditArch = unix.AUDIT_ARCH_X86_64

var calls = map[uint64]call{
	unix.SYS_OPEN:              {op: "open", path: 0, dirfd: noDir, flags: 1},
	unix.SYS_OPENAT:            {op: "open", path: 1, dirfd: 0, flags: 2},
	unix.SYS_OPENAT2:           {op: "open", path: 1, dirfd: 0, flags: noFlags},
	unix.SYS_STAT:              {op: "stat", path: 0, dirfd: noDir, flags: noFlags},
	unix.SYS_LSTAT:             {op: "stat", path: 0, dirfd: noDir, flags: noFlags},
	unix.SYS_NEWFSTATAT:        {op: "stat", path: 1, dirfd: 0, flags: noFlags},
	unix.SYS_STATX:             {op: "stat", path: 1, dirfd: 0, flags: noFlags},
	unix.SYS_ACCESS:            {op: "stat", path: 0, dirfd: noDir, flags: noFlags},
	unix.SYS_FACCESSAT:         {op: "stat", path: 1, dirfd: 0, flags: noFlags},
	unix.SYS_FACCESSAT2:        {op: "stat", path: 1, dirfd: 0, flags: noFlags},
	unix.SYS_READLINK:          {op: "open", path: 0, dirfd: noDir, flags: noFlags},
	unix.SYS_READLINKAT:        {op: "open", path: 1, dirfd: 0, flags: noFlags},
	unix.SYS_EXECVE:            {op: "open", path: 0, dirfd: noDir, flags: noFlags},
	unix.SYS_EXECVEAT:          {op: "open", path: 1, dirfd: 0, flags: noFlags},
	unix.SYS_STATFS:            {op: "stat", path: 0, dirfd: noDir, flags: noFlags},
	unix.SYS_GETXATTR:          {op: "stat", path: 0, dirfd: noDir, flags: noFlags},
	unix.SYS_LGETXATTR:         {op: "stat", path: 0, dirfd: noDir, flags: noFlags},
	unix.SYS_LISTXATTR:         {op: "stat", path: 0, dirfd: noDir, flags: noFlags},
	unix.SYS_LLISTXATTR:        {op: "stat", path: 0, dirfd: noDir, flags: noFlags},
	unix.SYS_RENAME:            {op: OpWrite, path: 1, dirfd: noDir, flags: noFlags},
	unix.SYS_RENAMEAT:          {op: OpWrite, path: 3, dirfd: 2, flags: noFlags},
	unix.SYS_RENAMEAT2:         {op: OpWrite, path: 3, dirfd: 2, flags: noFlags},
	unix.SYS_NAME_TO_HANDLE_AT: {lossy: true},
	unix.SYS_OPEN_BY_HANDLE_AT: {lossy: true},
	unix.SYS_IO_URING_SETUP:    {lossy: true},
}

func decode(r *regs) (uint64, [5]uint64) {
	return r[15], [5]uint64{r[14], r[13], r[12], r[7], r[9]}
}

var archBenign = []int{
	unix.SYS_ARCH_PRCTL, unix.SYS_POLL, unix.SYS_SELECT, unix.SYS_PIPE, unix.SYS_DUP2, unix.SYS_PAUSE, unix.SYS_ALARM,
	unix.SYS_GETPGRP, unix.SYS_FORK, unix.SYS_VFORK, unix.SYS_EPOLL_WAIT, unix.SYS_EPOLL_CREATE, unix.SYS_GETDENTS,
	unix.SYS_EVENTFD, unix.SYS_SIGNALFD, unix.SYS_GETTIMEOFDAY, unix.SYS_TIME, unix.SYS_GETRLIMIT, unix.SYS_SET_THREAD_AREA,
}
