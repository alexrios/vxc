//go:build !unix

package app

import "os"

type fileID struct{}

func idOf(os.FileInfo) (fileID, bool) { return fileID{}, false }
