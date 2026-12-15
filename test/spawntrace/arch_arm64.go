//go:build linux && arm64

package spawntrace

import "golang.org/x/sys/unix"

const auditArch = unix.AUDIT_ARCH_AARCH64

var calls = map[uint64]call{
	unix.SYS_OPENAT:            {op: "open", path: 1, dirfd: 0, flags: 2},
	unix.SYS_OPENAT2:           {op: "open", path: 1, dirfd: 0, flags: noFlags},
	unix.SYS_NEWFSTATAT:        {op: "stat", path: 1, dirfd: 0, flags: noFlags},
	unix.SYS_STATX:             {op: "stat", path: 1, dirfd: 0, flags: noFlags},
	unix.SYS_FACCESSAT:         {op: "stat", path: 1, dirfd: 0, flags: noFlags},
	unix.SYS_FACCESSAT2:        {op: "stat", path: 1, dirfd: 0, flags: noFlags},
	unix.SYS_READLINKAT:        {op: "open", path: 1, dirfd: 0, flags: noFlags},
	unix.SYS_EXECVE:            {op: "open", path: 0, dirfd: noDir, flags: noFlags},
	unix.SYS_EXECVEAT:          {op: "open", path: 1, dirfd: 0, flags: noFlags},
	unix.SYS_STATFS:            {op: "stat", path: 0, dirfd: noDir, flags: noFlags},
	unix.SYS_GETXATTR:          {op: "stat", path: 0, dirfd: noDir, flags: noFlags},
	unix.SYS_LGETXATTR:         {op: "stat", path: 0, dirfd: noDir, flags: noFlags},
	unix.SYS_LISTXATTR:         {op: "stat", path: 0, dirfd: noDir, flags: noFlags},
	unix.SYS_LLISTXATTR:        {op: "stat", path: 0, dirfd: noDir, flags: noFlags},
	unix.SYS_RENAMEAT:          {op: OpWrite, path: 3, dirfd: 2, flags: noFlags},
	unix.SYS_RENAMEAT2:         {op: OpWrite, path: 3, dirfd: 2, flags: noFlags},
	unix.SYS_NAME_TO_HANDLE_AT: {lossy: true},
	unix.SYS_OPEN_BY_HANDLE_AT: {lossy: true},
	unix.SYS_IO_URING_SETUP:    {lossy: true},
}

func decode(r *regs) (uint64, [5]uint64) {
	return r[8], [5]uint64{r[0], r[1], r[2], r[3], r[4]}
}

var archBenign = []int{unix.SYS_GETTIMEOFDAY, unix.SYS_GETRLIMIT}
