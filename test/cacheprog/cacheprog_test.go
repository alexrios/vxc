package cacheprog_test

import (
	"bufio"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/vxc/kit/cache"
	"github.com/versatile-sh/vxc/test/cacheprog"
)

type reply struct {
	ID            int64
	Err           string
	KnownCommands []string
	Miss          bool
	OutputID      []byte
	Size          int64
	DiskPath      string
}

func session(t *testing.T, srv *cacheprog.Server, lines ...string) []reply {
	t.Helper()
	pr, pw := io.Pipe()
	var out strings.Builder
	done := make(chan error, 1)
	go func() { done <- srv.Serve(pr, &out) }()
	for _, l := range lines {
		if _, err := io.WriteString(pw, l+"\n"); err != nil {
			t.Fatal(err)
		}
	}
	if err := pw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	var rs []reply
	sc := bufio.NewScanner(strings.NewReader(out.String()))
	for sc.Scan() {
		var r reply
		if err := json.Unmarshal(sc.Bytes(), &r); err != nil {
			t.Fatal(err)
		}
		rs = append(rs, r)
	}
	return rs
}

func put(id int, action, output, body string) []string {
	b, _ := json.Marshal([]byte(body))
	return []string{fmt.Sprintf(`{"ID":%d,"Command":"put","ActionID":"%s","OutputID":"%s","BodySize":%d}`, id, b64(action), b64(output), len(body)), string(b)}
}

func b64(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

func TestProtocolLocalAndRemote(t *testing.T) {
	remote := cache.NewMemory()
	a := &cacheprog.Server{Local: cache.Dir(t.TempDir()), Remote: remote, Now: time.Now}
	get := fmt.Sprintf(`{"ID":1,"Command":"get","ActionID":"%s"}`, b64("act"))
	rs := session(t, a, get, `{"ID":2,"Command":"close"}`)
	if len(rs) != 3 || len(rs[0].KnownCommands) != 3 || !rs[1].Miss {
		t.Fatalf("an empty cache misses: %+v", rs)
	}
	if rs = session(t, a, append(put(1, "act", "out", "hello"), `{"ID":2,"Command":"close"}`)...); rs[1].Err != "" || rs[1].DiskPath == "" {
		t.Fatalf("put: %+v", rs)
	}
	rs = session(t, a, get, `{"ID":2,"Command":"close"}`)
	if rs[1].Miss || string(rs[1].OutputID) != "out" || rs[1].Size != 5 {
		t.Fatalf("get after put: %+v", rs)
	}
	if b, err := os.ReadFile(rs[1].DiskPath); err != nil || string(b) != "hello" {
		t.Fatalf("disk path %q: %q %v", rs[1].DiskPath, b, err)
	}
	second := &cacheprog.Server{Local: cache.Dir(t.TempDir()), Remote: remote, Now: time.Now}
	rs = session(t, second, get, `{"ID":2,"Command":"close"}`)
	if rs[1].Miss || rs[1].Size != 5 {
		t.Fatalf("a second machine must hit the remote: %+v", rs)
	}
	if b, err := os.ReadFile(rs[1].DiskPath); err != nil || string(b) != "hello" || !strings.HasPrefix(rs[1].DiskPath, string(second.Local)) {
		t.Fatalf("remote body not local: %q %q %v", rs[1].DiskPath, b, err)
	}
}

func TestGoCommandReusesAnotherMachinesBuild(t *testing.T) {
	if testing.Short() {
		t.Skip("builds vxtest and runs the go command")
	}
	bin := filepath.Join(t.TempDir(), "vxtest")
	build := exec.CommandContext(t.Context(), "go", "build", "-o", bin, "github.com/versatile-sh/vxc/test/cmd/vxtest")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	srv := httptest.NewServer(cache.Handler(cache.Dir(t.TempDir())))
	defer srv.Close()
	mod := t.TempDir()
	for name, body := range map[string]string{"go.mod": "module example.com/g\n\ngo 1.22\n", "p/p.go": "package p\n\nfunc P() int { return 1 }\n"} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(mod, name)), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(mod, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	machine := func() string {
		cmd := exec.CommandContext(t.Context(), "go", "build", "-x", "./p")
		cmd.Dir = mod
		cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=", "GOCACHE="+t.TempDir(), "GOCACHEPROG="+bin+" cacheprog -dir "+t.TempDir()+" -remote "+srv.URL)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		return string(out)
	}
	if first := machine(); !strings.Contains(first, "/compile ") {
		t.Fatalf("the first machine must compile p:\n%s", first)
	}
	if second := machine(); strings.Contains(second, "/compile ") && strings.Contains(second, "example.com/g/p") {
		t.Fatalf("the second machine must reuse p from the remote:\n%s", second)
	}
}

type panickingStore struct{ cache.Store }

func TestAGetThatPanicsIsAMissAndTheServerKeepsServing(t *testing.T) {
	srv := &cacheprog.Server{Local: cache.Dir(t.TempDir()), Remote: panickingStore{}, Now: time.Now}
	get := fmt.Sprintf(`{"ID":1,"Command":"get","ActionID":"%s"}`, b64("act"))
	rs := session(t, srv, get, `{"ID":2,"Command":"nope"}`, `{"ID":3,"Command":"close"}`)
	var miss, unknown, closed bool
	for _, r := range rs {
		miss = miss || r.ID == 1 && r.Miss
		unknown = unknown || r.ID == 2 && r.Err != ""
		closed = closed || r.ID == 3
	}
	if !miss || !unknown || !closed {
		t.Fatalf("replies %+v: want a miss for the panicking get, an error for the unknown command and a close", rs)
	}
}
