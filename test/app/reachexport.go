package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/versatile-sh/vxc/kit/safe"
	"github.com/versatile-sh/vxc/test/reach"
	"github.com/versatile-sh/vxc/test/selection"
)

type pendingExports struct {
	group safe.Group
	files map[string]string
}

func (p *pendingExports) wait() map[string]string {
	p.group.Wait()
	return p.files
}

func startExports(ctx context.Context, o options, ld loaded, in selection.Input) *pendingExports {
	pending := &pendingExports{}
	var outside []string
	for _, p := range ld.res.Packages {
		if p.ForTest != "" || strings.HasSuffix(p.ImportPath, ".test") || p.Dir == "" {
			continue
		}
		if p.Standard || !strings.HasPrefix(p.Dir+string(filepath.Separator), in.Root+string(filepath.Separator)) {
			outside = append(outside, p.ImportPath)
		}
	}
	slices.Sort(outside)
	pending.group.Spawn(func() { pending.files = exportFiles(ctx, in.Root, o, ld, outside) })
	return pending
}

func exportFiles(ctx context.Context, dir string, o options, ld loaded, paths []string) map[string]string {
	if getenv(ctx, "VXTEST_REACH_SOURCE") != "" || len(paths) == 0 {
		return nil
	}
	args := []string{"list", "-export", "-e", "-f", "{{.ImportPath}}\t{{.Export}}"}
	if g := parseGoFlags(append(strings.Fields(ld.env["GOFLAGS"]), o.goFlags...)); g.hasTags || g.race {
		if g.hasTags {
			args = append(args, "-tags", strings.Join(g.tags, ","))
		}
		if g.race {
			args = append(args, "-race")
		}
	}
	out, err := command(ctx, dir, "go", append(args, paths...)...).Output()
	if err != nil {
		return nil
	}
	files := map[string]string{}
	for _, line := range strings.Split(string(out), "\n") {
		if path, file, ok := strings.Cut(line, "\t"); ok && file != "" {
			files[path] = file
		}
	}
	return files
}

type factStore struct{ dir string }

func (s factStore) path(key string) string {
	sum := sha256.Sum256([]byte(key))
	name := hex.EncodeToString(sum[:])
	return filepath.Join(s.dir, name[:2], name+".json")
}

func (s factStore) Load(key string) (reach.Fact, bool) {
	var f reach.Fact
	if s.dir == "" {
		return f, false
	}
	raw, err := os.ReadFile(s.path(key))
	if err != nil || json.Unmarshal(raw, &f) != nil {
		return reach.Fact{}, false
	}
	return f, true
}

func (s factStore) Store(key string, f reach.Fact) {
	if s.dir == "" {
		return
	}
	raw, err := json.Marshal(f)
	if err != nil {
		return
	}
	dest := s.path(key)
	if err := os.MkdirAll(filepath.Dir(dest), 0o750); err != nil {
		return
	}
	tmp, err := os.CreateTemp(filepath.Dir(dest), "fact-*")
	if err != nil {
		return
	}
	_, werr := tmp.Write(raw)
	cerr := tmp.Close()
	if werr != nil || cerr != nil || os.Rename(tmp.Name(), dest) != nil {
		_ = os.Remove(tmp.Name())
	}
}
