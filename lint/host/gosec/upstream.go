package gosec

import (
	"github.com/versatile-sh/vxc/lint/host/internal/upstream/securego/gosec"
)

// GoVersion returns the version the oracle's upstream gosec uses.
func GoVersion() (int, int, int) {
	return gosec.GoVersion()
}
