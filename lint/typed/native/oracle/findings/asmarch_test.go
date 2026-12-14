package findings_test

import (
	"os"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/lint/typed"
	"github.com/versatile-sh/vxc/lint/typed/internal/oracletest"
	"github.com/versatile-sh/vxc/lint/typed/native/asmdecl"
)

var asmTargets = []string{
	"linux/386", "linux/arm", "linux/mips64", "linux/s390x", "linux/ppc64", "linux/mipsle", "linux/loong64", "js/wasm", "linux/riscv64",
	"wasip1/wasm/wasm32",
}

var hostBound = map[string]bool{"asmdecl": true, "framepointer": true}

func onRecordedHost() bool { return runtime.GOOS+"/"+runtime.GOARCH == oracletest.RecordedHost }

func TestAsmdeclMatchesTheHostedOneOnEveryArchitecture(t *testing.T) {
	t.Parallel()
	if runtime.GOOS+"/"+runtime.GOARCH != oracletest.RecordedHost {
		t.Skipf("asmdecl falls back to the GOARCH of the process for a file with no +build line, and the records hold for %s only", oracletest.RecordedHost)
	}
	if !oracletest.Selected(t, "asmdecl") {
		t.Log("-oracle.rules leaves asmdecl out")
		return
	}
	pairs := []oracletest.Pair{{Want: oracletest.HostedAnalyzer("asmdecl"), Got: asmdecl.Analyzer}}
	for _, target := range asmTargets {
		t.Run(target, func(t *testing.T) {
			t.Parallel()
			parts := strings.Split(target, "/")
			env := slices.DeleteFunc(os.Environ(), func(kv string) bool {
				return strings.HasPrefix(kv, "GOOS=") || strings.HasPrefix(kv, "GOARCH=") || strings.HasPrefix(kv, "GOFLAGS=")
			})
			flags := "GOFLAGS="
			if len(parts) == 3 {
				flags += "-tags=" + parts[2]
			}
			env = append(env, "GOOS="+parts[0], "GOARCH="+parts[1], flags)
			compared := 0
			for _, f := range oracletest.Fixtures(t) {
				if f.Set != "upstream" || f.Check != "asmdecl" {
					continue
				}
				dir := f.Module(t)
				verdicts, res := oracletest.Compare(t, dir, typed.GoList{Environ: env}, pairs)
				for _, fd := range res.Findings {
					if fd.Rule == "typecheck" {
						t.Fatalf("%s does not type-check for %s, so its package was not compared: %s", dir, target, fd)
					}
				}
				for _, v := range verdicts {
					for _, list := range [][]string{v.Hosted, v.Diffs} {
						for i := range list {
							list[i] = oracletest.MachineIndependent(list[i], dir)
						}
					}
					for _, d := range v.Diffs {
						t.Errorf("%s: %s", f.Dir, d)
					}
					compared += v.Compared
				}
				f.Recorded(t, "."+strings.Join(parts, "-"), verdicts)
			}
			if compared == 0 {
				t.Fatal("the hosted asmdecl reported nothing on its test data for " + target)
			}
			t.Logf("%d diagnostics compared", compared)
		})
	}
}
