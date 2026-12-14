package ci

import (
	"path/filepath"
	"testing"
)

func TestChooseRunnerCacheDirPrecedence(t *testing.T) {
	bin := fakeVxtest(t, 0, fakeEvents)
	state := t.TempDir()
	explicit := t.TempDir()
	fromEnv := t.TempDir()
	cases := []struct {
		name string
		opts Options
		env  string
		want string
	}{
		{"flag beats env and state", Options{VxtestCache: explicit, CacheDir: state, VxtestBin: bin}, fromEnv, explicit},
		{"env beats state", Options{CacheDir: state, VxtestBin: bin}, fromEnv, fromEnv},
		{"state default is stable under the state dir", Options{CacheDir: state, VxtestBin: bin}, "", filepath.Join(state, "vxtest")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("VXTEST_CACHE", c.env)
			if got := chooseRunner(c.opts); got.cache != c.want {
				t.Fatalf("cache = %q, want %q", got.cache, c.want)
			}
		})
	}
}

func setupFixture(t *testing.T) (Options, []string) {
	t.Helper()
	dir := fixture(t, map[string]string{
		"go.mod":       "module example.com/fx\n\ngo 1.22\n",
		"web/web.go":   "package web\n\nimport _ \"example.com/fx/lib\"\n",
		"lib/lib.go":   "package lib\n",
		"other/o.go":   "package other\n",
		"README.md":    "docs\n",
		"web/data.txt": "x\n",
	})
	return Options{Dir: dir, CacheDir: t.TempDir()}, []string{"example.com/fx/web"}
}

func rememberedKey(t *testing.T, opts Options, bare []string) (string, bool) {
	t.Helper()
	st, ok := loadSetup(opts.CacheDir)
	if !ok {
		return "", false
	}
	key, ok := setupKey(t.Context(), opts, bare, st.Dirs)
	return key, ok && key == st.Key
}

func TestSetupCheckIsReusedWhileItsPackagesAndDepsAreUntouched(t *testing.T) {
	opts, bare := setupFixture(t)
	if got := checkedSetupFailures(t.Context(), opts, bare); len(got) != 0 {
		t.Fatalf("clean package flagged: %v", got)
	}
	st, ok := loadSetup(opts.CacheDir)
	if !ok || len(st.Dirs) != 2 {
		t.Fatalf("scope must be the package and its module-local dependency: %+v", st)
	}
	write(t, opts.Dir, map[string]string{"README.md": "more\n", "other/o.go": "package other\n\nvar X = 1\n"})
	git(t, opts.Dir, "commit", "-q", "-am", "unrelated")
	if _, same := rememberedKey(t, opts, bare); !same {
		t.Fatal("a commit outside the package and its deps must keep the remembered setup")
	}
}

func TestSetupCheckRerunsWhenADependencyBreaks(t *testing.T) {
	opts, bare := setupFixture(t)
	checkedSetupFailures(t.Context(), opts, bare)
	write(t, opts.Dir, map[string]string{"lib/lib.go": "package lib\n\nvar X int = \"s\"\n"})
	git(t, opts.Dir, "commit", "-q", "-am", "break the dependency")
	got := checkedSetupFailures(t.Context(), opts, bare)
	if _, flagged := got["example.com/fx/web"]; !flagged {
		t.Fatalf("a dependency break behind a remembered setup went unseen: %v", got)
	}
	write(t, opts.Dir, map[string]string{"README.md": "docs again\n"})
	git(t, opts.Dir, "commit", "-q", "-am", "docs only")
	again := checkedSetupFailures(t.Context(), opts, bare)
	if _, flagged := again["example.com/fx/web"]; !flagged {
		t.Fatalf("a remembered failure must still be reported: %v", again)
	}
	write(t, opts.Dir, map[string]string{"lib/lib.go": "package lib\n"})
	git(t, opts.Dir, "commit", "-q", "-am", "fix")
	if fixed := checkedSetupFailures(t.Context(), opts, bare); len(fixed) != 0 {
		t.Fatalf("a fixed package stayed flagged: %v", fixed)
	}
}

func TestSetupCheckIsNotRememberedOnADirtyScope(t *testing.T) {
	opts, bare := setupFixture(t)
	checkedSetupFailures(t.Context(), opts, bare)
	write(t, opts.Dir, map[string]string{"lib/extra.go": "package lib\n"})
	st, _ := loadSetup(opts.CacheDir)
	if _, ok := setupKey(t.Context(), opts, bare, st.Dirs); ok {
		t.Fatal("an untracked file in scope must bypass the remembered setup")
	}
}

func TestSetupCheckRerunsWhenModuleFilesChange(t *testing.T) {
	opts, bare := setupFixture(t)
	checkedSetupFailures(t.Context(), opts, bare)
	write(t, opts.Dir, map[string]string{"go.mod": "module example.com/fx\n\ngo 1.23\n"})
	git(t, opts.Dir, "commit", "-q", "-am", "bump go")
	if _, same := rememberedKey(t, opts, bare); same {
		t.Fatal("a go.mod change must invalidate the remembered setup")
	}
}

func TestTransientSetupFailuresAreNotRemembered(t *testing.T) {
	if !transient(map[string]string{"a": "[setup failed] dial tcp: i/o timeout"}) || transient(map[string]string{"a": "[setup failed] pattern dist: no matching files found"}) {
		t.Fatal("transient classification wrong")
	}
}
