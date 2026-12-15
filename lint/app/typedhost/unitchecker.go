package typedhost

import (
	"os"
	"strings"

	"golang.org/x/tools/go/analysis/unitchecker"

	"github.com/versatile-sh/vxc/lint/typed/native/fixsuite"
)

// IsUnitcheckerArgs reports whether args invoke the go vet/fix unitchecker protocol (-V, -flags, *.cfg, or unitchecker).
func IsUnitcheckerArgs(args []string) bool {
	if len(args) == 0 {
		return false
	}
	if args[0] == "unitchecker" {
		return true
	}
	for _, a := range args {
		if a == "-V" || strings.HasPrefix(a, "-V=") || a == "-flags" || a == "--flags" {
			return true
		}
	}
	last := args[len(args)-1]
	return !strings.HasPrefix(last, "-") && strings.HasSuffix(last, ".cfg")
}

// RunUnitchecker runs the Go 1.27 cmd/fix native analyzer suite through analysis/unitchecker.Main.
func RunUnitchecker(args []string) {
	if len(args) > 0 && args[0] == "unitchecker" {
		os.Args = append([]string{os.Args[0]}, args[1:]...)
	}
	unitchecker.Main(fixsuite.Analyzers()...)
}
