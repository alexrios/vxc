//go:build !linux

package mutate

import "io/fs"

func fileStamp(info fs.FileInfo) (int64, uint64) {
	return info.ModTime().UnixNano(), 0
}
