//go:build unix

package app

import (
	"os"
	"syscall"
)

type fileID struct{ dev, ino uint64 }

func idOf(info os.FileInfo) (fileID, bool) {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return fileID{}, false
	}
	return fileID{widen(st.Dev), widen(st.Ino)}, true
}

func widen[T ~int32 | ~uint32 | ~int64 | ~uint64](v T) uint64 { return uint64(v) }
