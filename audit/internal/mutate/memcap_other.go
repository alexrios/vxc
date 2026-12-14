//go:build !linux

package mutate

import "os"

func residentBytes(int) int64 {
	return 0
}

func killGroup(int) {}

func peakResident(*os.ProcessState) int64 {
	return 0
}
