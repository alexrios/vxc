//go:build parity

package oracletest

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Corpora are the checkouts under VX_CORPUS the parity tests compare on.
var Corpora = []string{"cobra", "etcd", "prometheus", "hugo", "kubernetes"}

// GoRoot names the trees of GOROOT the parity tests compare on and their directories under it.
var GoRoot = []struct{ Name, Dir string }{{"std", "src"}, {"cmd", filepath.Join("src", "cmd")}}

// KnownUnloaded is how many test data modules of upstream fail to load: sa1019/go1.0 and sa5008/go1.0 import modules
// the cache lacks.
const KnownUnloaded = 2

const upstreamStaticcheck = "honnef.co/go/tools@v0.8.2"

// UpstreamModule downloads the staticcheck module the hosted checks come from and returns its directory.
func UpstreamModule(t *testing.T) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "go", "mod", "download", "-json", upstreamStaticcheck)
	cmd.Dir = t.TempDir()
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go mod download %s: %v", upstreamStaticcheck, err)
	}
	var m struct{ Dir string }
	if err := json.Unmarshal(out, &m); err != nil || m.Dir == "" {
		t.Fatalf("go mod download %s: no directory in %q: %v", upstreamStaticcheck, out, err)
	}
	return m.Dir
}
