package envshape

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var digits = regexp.MustCompile(`go-build[0-9]+`)

func stable(p string) string { return digits.ReplaceAllString(p, "go-buildN") }

func TestShape(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cwd, _ := os.Getwd()
	envBytes := 0
	for _, e := range os.Environ() {
		envBytes += len(e)
	}
	fmt.Printf("SHAPE argv0len=%d base=%s exelen=%d exebase=%s path=%d pwd=%t argslen=%d nargs=%d envn=%d envbytes=%d cwdlen=%d libdirlen=%d\n",
		len(stable(os.Args[0])), filepath.Base(os.Args[0]), len(stable(exe)), filepath.Base(exe),
		len(strings.Split(os.Getenv("PATH"), string(os.PathListSeparator))), os.Getenv("PWD") == cwd,
		len(stable(strings.Join(os.Args, " "))), len(os.Args), len(os.Environ()), envBytes, len(cwd), len(stable(filepath.Dir(filepath.Dir(exe)))))
}
