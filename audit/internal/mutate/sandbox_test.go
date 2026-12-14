package mutate

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/golist"
)

func treeHash(t *testing.T, root string) string {
	t.Helper()
	h := sha256.New()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		fmt.Fprintf(h, "%s %v\n", rel, info.Mode())
		if info.Mode().IsRegular() {
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			h.Write(b)
		}
		return nil
	})
	if err != nil {
		return "unreadable: " + err.Error()
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

func copyDestroyFixture(t *testing.T) string {
	t.Helper()
	dst := filepath.Join(t.TempDir(), "destroy")
	if out, err := exec.Command("cp", "-r", filepath.Join("testdata", "destroy"), dst).CombinedOutput(); err != nil {
		t.Fatalf("cp: %v %s", err, out)
	}
	t.Cleanup(func() {
		exec.Command("chmod", "-R", "u+rwx", dst).Run()
	})
	return dst
}

func runDestroy(t *testing.T, root string, unsafe bool) (int, error) {
	t.Helper()
	pkgs, err := golist.Load(t.Context(), root, []string{"./..."})
	if err != nil {
		t.Fatal(err)
	}
	m, err := Run(t.Context(), Options{Root: root, Jobs: 2, Operators: "cond", UnsafeInPlace: unsafe, Log: os.Stderr}, pkgs)
	if err != nil {
		return 0, err
	}
	killed := 0
	for _, mu := range m.Mutants {
		if mu.Status == "killed" {
			killed++
		}
	}
	return killed, nil
}

func TestMutantsCannotDamageTheCheckout(t *testing.T) {
	checkoutGuard(t)
}

func TestMutantsCannotDamageTheCheckoutInCopyMode(t *testing.T) {
	forceCopy = true
	defer func() { forceCopy = false }()
	checkoutGuard(t)
}

func checkoutGuard(t *testing.T) {
	root := copyDestroyFixture(t)
	before := treeHash(t, root)
	killed, err := runDestroy(t, root, false)
	if err != nil {
		if strings.Contains(err.Error(), "cannot sandbox") {
			t.Skipf("no sandbox here: %v", err)
		}
		t.Fatal(err)
	}
	if killed < 2 {
		t.Fatalf("killed = %d, want the wipe and the lock mutants killed", killed)
	}
	if after := treeHash(t, root); after != before {
		t.Fatalf("the sandboxed run changed the checkout: %s != %s", after, before)
	}
}

func TestUnsandboxedRunDoesDamageTheFixture(t *testing.T) {
	root := copyDestroyFixture(t)
	before := treeHash(t, root)
	if _, err := runDestroy(t, root, true); err != nil {
		return
	}
	if after := treeHash(t, root); after == before {
		t.Skip("the unsandboxed run left the fixture intact, so the guard above proves nothing here")
	}
}

func TestLaneIsByteIdenticalToTheTemplateAfterDestructiveRuns(t *testing.T) {
	src := copyDestroyFixture(t)
	if err := os.MkdirAll(filepath.Join(src, "sub", "deep"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "sub", "deep", "data.txt"), []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("destroy.go", filepath.Join(src, "link.go")); err != nil {
		t.Fatal(err)
	}
	forceCopy = true
	defer func() { forceCopy = false }()
	ctx, closeSandbox, err := withSandbox(t.Context(), src, false, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	defer closeSandbox()
	sb := sandboxOf(ctx)
	tmpl, err := sb.template(src)
	if err != nil {
		t.Fatal(err)
	}
	want := treeHash(t, tmpl)
	if got := treeHash(t, src); got != want {
		t.Fatalf("template differs from the module: %s != %s", got, want)
	}
	damage := []func(root string){
		func(root string) { os.RemoveAll(filepath.Join(root, "sub")) },
		func(root string) { os.Chmod(filepath.Join(root, "sub", "deep"), 0) },
		func(root string) { os.Chmod(root, 0) },
		func(root string) { os.WriteFile(filepath.Join(root, "destroy.go"), []byte("package x"), 0o644) },
		func(root string) { os.WriteFile(filepath.Join(root, "new.txt"), []byte("new"), 0o644) },
		func(root string) {
			os.Remove(filepath.Join(root, "link.go"))
			os.WriteFile(filepath.Join(root, "link.go"), nil, 0o644)
		},
		func(root string) { os.Chmod(filepath.Join(root, "destroy_test.go"), 0) },
		func(root string) { os.RemoveAll(root + "/.") },
	}
	for i, d := range damage {
		l, dir, err := sb.acquire(src)
		if err != nil {
			t.Fatal(err)
		}
		if got := treeHash(t, l.root); got != want {
			t.Fatalf("round %d: lane starts different from the template", i)
		}
		d(dir)
		sb.release(l)
		l2, _, err := sb.acquire(src)
		if err != nil {
			t.Fatal(err)
		}
		if l2 != l {
			t.Fatalf("round %d: the lane was discarded instead of reset", i)
		}
		if got := treeHash(t, l2.root); got != want {
			t.Fatalf("round %d: lane differs from the template after the reset", i)
		}
		sb.release(l2)
	}
}

func TestResetIsExactForWritesOutsideThePackageWithoutWalkingTheTree(t *testing.T) {
	src := copyDestroyFixture(t)
	for _, dir := range []string{"pkg/inner", "other/deep", "third"} {
		if err := os.MkdirAll(filepath.Join(src, dir), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(src, dir, "data.txt"), []byte("data"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	forceCopy = true
	defer func() { forceCopy = false }()
	ctx, closeSandbox, err := withSandbox(t.Context(), src, false, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	defer closeSandbox()
	sb := sandboxOf(ctx)
	tmpl, err := sb.template(src)
	if err != nil {
		t.Fatal(err)
	}
	want := treeHash(t, tmpl)
	damage := []func(root string){
		func(root string) {
			os.WriteFile(filepath.Join(root, "other", "deep", "data.txt"), []byte("changed in place"), 0o644)
		},
		func(root string) { os.WriteFile(filepath.Join(root, "other", "stray.txt"), []byte("stray"), 0o644) },
		func(root string) { os.RemoveAll(filepath.Join(root, "third")) },
		func(root string) {
			os.MkdirAll(filepath.Join(root, "made", "deeper"), 0o755)
			os.WriteFile(filepath.Join(root, "made", "deeper", "f"), []byte("x"), 0o644)
		},
		func(root string) { os.Rename(filepath.Join(root, "other"), filepath.Join(root, "moved")) },
		func(root string) { os.Chmod(filepath.Join(root, "pkg", "inner", "data.txt"), 0) },
		func(root string) { os.WriteFile(filepath.Join(root, "root-file"), []byte("x"), 0o644) },
	}
	for round := 0; round < 2; round++ {
		for i, d := range damage {
			l, dir, err := sb.acquire(filepath.Join(src, "pkg"))
			if err != nil {
				t.Fatal(err)
			}
			if got := treeHash(t, l.root); got != want {
				t.Fatalf("round %d damage %d: the next run starts on a dirty tree", round, i)
			}
			if l.tr == nil {
				t.Skip("no change tracking here")
			}
			d(l.root)
			_ = dir
			sb.release(l)
			if l.tr == nil {
				t.Fatalf("round %d damage %d: tracking was dropped", round, i)
			}
		}
	}
	l, _, err := sb.acquire(filepath.Join(src, "pkg"))
	if err != nil {
		t.Fatal(err)
	}
	if got := treeHash(t, l.root); got != want {
		t.Errorf("lane differs from the template after every kind of damage")
	}
}

func TestResetOnAModuleTheSizeOfKubernetesCostsWhatWasChanged(t *testing.T) {
	if testing.Short() {
		t.Skip("writes a 24000 file tree")
	}
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "go.mod"), []byte("module big\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for d := 0; d < 3000; d++ {
		dir := filepath.Join(src, fmt.Sprintf("a%d", d/50), fmt.Sprintf("b%d", d))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		for f := 0; f < 8; f++ {
			if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("f%d.go", f)), make([]byte, 2000), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	forceCopy = true
	defer func() { forceCopy = false }()
	ctx, closeSandbox, err := withSandbox(t.Context(), src, false, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	defer closeSandbox()
	sb := sandboxOf(ctx)
	l, _, err := sb.acquire(filepath.Join(src, "a0", "b0"))
	if err != nil {
		t.Fatal(err)
	}
	if l.tr == nil {
		t.Skip("no change tracking here")
	}
	start := time.Now()
	const rounds = 20
	for i := 0; i < rounds; i++ {
		os.WriteFile(filepath.Join(l.root, "a10", "b500", "f1.go"), []byte("changed"), 0o644)
		os.WriteFile(filepath.Join(l.root, "a0", "b0", "new.txt"), []byte("new"), 0o644)
		if err := l.reset(); err != nil {
			t.Fatal(err)
		}
	}
	each := time.Since(start) / rounds
	t.Logf("reset of a 24000 file lane with two dirty files: %v", each)
	if each > 100*time.Millisecond {
		t.Errorf("reset took %v, the cost of walking the tree", each)
	}
	b, _ := os.ReadFile(filepath.Join(l.root, "a10", "b500", "f1.go"))
	if len(b) != 2000 {
		t.Errorf("the changed file was not restored")
	}
}

func TestSandboxWritesNeverReachTheSourceTree(t *testing.T) {
	src := filepath.Join(t.TempDir(), "mod")
	for rel, body := range map[string]string{
		"go.mod":          "module example.com/fx\n\ngo 1.22\n",
		"a.go":            "package fx\n\nfunc A() int { return 1 }\n",
		"sub/b.go":        "package sub\n",
		"testdata/in.txt": "input\n",
	} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(src, rel)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(src, rel), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	before := treeHash(t, src)
	base := t.TempDir()
	sb := &sandboxState{mode: modeCopy, base: base, tmpl: map[string]*template{}, free: map[string][]*lane{}}
	l, laneDir, err := sb.acquire(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"a.go", "sub/b.go", "testdata/in.txt"} {
		f, err := os.OpenFile(filepath.Join(laneDir, rel), os.O_WRONLY|os.O_TRUNC, 0)
		if err != nil {
			t.Fatal(err)
		}
		f.WriteString("mutated\n")
		f.Close()
		if err := os.Chmod(filepath.Join(laneDir, rel), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if got := treeHash(t, src); got != before {
		t.Fatal("a write inside the sandbox changed the source tree")
	}
	sb.release(l)
	if got := treeHash(t, src); got != before {
		t.Fatal("resetting the sandbox changed the source tree")
	}
}

func TestAFullRunNeverWritesTheHardlinkedSourceTree(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a fixture module")
	}
	t.Setenv("GOWORK", "off")
	for _, loader := range []string{TypeLoaderGo, TypeLoaderVxc} {
		root := copyFixture(t)
		pkgs, err := golist.Load(t.Context(), root, []string{"./..."})
		if err != nil {
			t.Fatal(err)
		}
		before := treeHash(t, root)
		if _, err := Run(t.Context(), Options{Root: root, Jobs: 2, Selection: "cover", TypeLoader: loader}, pkgs); err != nil {
			t.Fatal(err)
		}
		if treeHash(t, root) != before {
			t.Fatalf("%s: a full run changed the source tree its sandbox template is hardlinked to", loader)
		}
	}
}
