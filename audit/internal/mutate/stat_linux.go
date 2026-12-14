//go:build linux

package mutate

import (
	"io/fs"
	"syscall"
)

func fileStamp(info fs.FileInfo) (int64, uint64) {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return info.ModTime().UnixNano(), 0
	}
	return int64(st.Ctim.Sec)*1e9 + int64(st.Ctim.Nsec), st.Ino
}
