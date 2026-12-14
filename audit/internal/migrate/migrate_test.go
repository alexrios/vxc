package migrate

import (
	"bytes"
	"encoding/json"
	"github.com/versatile-sh/vxc/audit/internal/policy"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/audit/internal/engine"
)

func copyTree(t *testing.T, src string) string {
	t.Helper()
	dst := t.TempDir()
	err := filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	return dst
}

func golden(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("testdata", "golden", name)
	if os.Getenv("UPDATE_GOLDEN") != "" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden %s: %v (run with UPDATE_GOLDEN=1)", name, err)
	}
	if !bytes.Equal(want, got) {
		t.Fatalf("golden %s differs\n--- want\n%s\n--- got\n%s", name, want, got)
	}
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func runCase(t *testing.T, fixture, from string, opts Options) (Result, string) {
	t.Helper()
	root := copyTree(t, filepath.Join("testdata", fixture))
	opts.Root, opts.From, opts.Env = root, from, []string{}
	if opts.Home == "" {
		opts.Home = filepath.Join(t.TempDir(), "nohome")
	}
	res, err := Run(opts)
	if err != nil {
		t.Fatal(err)
	}
	return res, root
}

func textOf(t *testing.T, res Result, dryRun bool) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := WriteText(&buf, res, dryRun); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func gapsJSON(t *testing.T, res Result) []byte {
	t.Helper()
	out, err := json.MarshalIndent(res.Gaps, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return append(out, '\n')
}

func TestGremlinsFullMigration(t *testing.T) {
	home := filepath.Join("testdata", "gremlins-home")
	abs, err := filepath.Abs(home)
	if err != nil {
		t.Fatal(err)
	}
	res, root := runCase(t, "gremlins", "gremlins", Options{CI: true, Home: abs})
	golden(t, "gremlins.txt", textOf(t, res, false))
	golden(t, "gremlins.gaps.json", gapsJSON(t, res))
	golden(t, "gremlins.config.yaml", readFile(t, filepath.Join(root, ".vxaudit.yaml")))
	golden(t, "gremlins.mutation.yml", readFile(t, filepath.Join(root, ".github", "workflows", "mutation.yml")))
	golden(t, "gremlins.Makefile", readFile(t, filepath.Join(root, "Makefile")))
}

func TestGremlinsDryRunWritesNothing(t *testing.T) {
	res, root := runCase(t, "gremlins", "gremlins", Options{CI: true, DryRun: true})
	golden(t, "gremlins.dry.txt", textOf(t, res, true))
	if _, err := os.Stat(filepath.Join(root, ".vxaudit.json")); err == nil {
		t.Fatal("dry run wrote the config")
	}
	got := readFile(t, filepath.Join(root, "Makefile"))
	want := readFile(t, filepath.Join("testdata", "gremlins", "Makefile"))
	if !bytes.Equal(got, want) {
		t.Fatalf("dry run changed the Makefile:\n%s", got)
	}
}

func TestGremlinsWithoutCIFlagKeepsLines(t *testing.T) {
	res, root := runCase(t, "gremlins", "gremlins", Options{})
	if res.Diff != "" {
		t.Fatalf("diff without -ci: %q", res.Diff)
	}
	got := readFile(t, filepath.Join(root, "Makefile"))
	if !strings.Contains(string(got), "gremlins unleash") {
		t.Fatalf("Makefile rewritten without -ci:\n%s", got)
	}
	if len(res.CI) == 0 || res.CI[0].Applied {
		t.Fatalf("ci changes = %+v", res.CI)
	}
}

func TestMutestingMigration(t *testing.T) {
	res, root := runCase(t, "mutesting", "go-mutesting", Options{CI: true})
	golden(t, "mutesting.txt", textOf(t, res, false))
	golden(t, "mutesting.gaps.json", gapsJSON(t, res))
	golden(t, "mutesting.config.yaml", readFile(t, filepath.Join(root, ".vxaudit.yaml")))
	golden(t, "mutesting.Makefile", readFile(t, filepath.Join(root, "Makefile")))
}

func TestGorgonMigration(t *testing.T) {
	res, root := runCase(t, "gorgon", "gorgon", Options{CI: true})
	golden(t, "gorgon.txt", textOf(t, res, false))
	golden(t, "gorgon.gaps.json", gapsJSON(t, res))
	golden(t, "gorgon.config.yaml", readFile(t, filepath.Join(root, ".vxaudit.yaml")))
	golden(t, "gorgon.mutate.sh", readFile(t, filepath.Join(root, "scripts", "mutate.sh")))
}

func TestAutoDetectsEveryPeer(t *testing.T) {
	res, _ := runCase(t, "mixed", "auto", Options{DryRun: true, CI: true})
	if got := strings.Join(res.Peers, ","); got != "gremlins,go-mutesting,gorgon" {
		t.Fatalf("peers = %s", got)
	}
	golden(t, "mixed.txt", textOf(t, res, true))
	var buf bytes.Buffer
	if err := WriteJSON(&buf, res); err != nil {
		t.Fatal(err)
	}
	golden(t, "mixed.json", buf.Bytes())
}

func TestEnvironmentVariablesOverrideTheFile(t *testing.T) {
	root := copyTree(t, filepath.Join("testdata", "gremlins"))
	res, err := Run(Options{Root: root, From: "gremlins", DryRun: true, Env: []string{"GREMLINS_UNLEASH_WORKERS=9", "GREMLINS_UNLEASH_THRESHOLD_EFFICACY=60", "GREMLINS_NOPE=1"}})
	if err != nil {
		t.Fatal(err)
	}
	var workers, score, unknown bool
	for _, m := range res.Mappings {
		workers = workers || (m.Setting == "unleash.workers=9" && m.Ours == "-j 9")
		score = score || (m.Setting == "unleash.threshold.efficacy=60" && m.Ours == "min_score 0.6")
		unknown = unknown || (m.Setting == "env:GREMLINS_NOPE=1" && m.Status == Unsupported)
	}
	if !workers || !score || !unknown {
		t.Fatalf("workers=%v score=%v unknown=%v", workers, score, unknown)
	}
}

func TestExistingConfigKeepsStricterGates(t *testing.T) {
	root := copyTree(t, filepath.Join("testdata", "mixed"))
	existing := `{"min_score": 0.95, "max_survived": 3, "fail_on": ["VXA100"]}`
	if err := os.WriteFile(filepath.Join(root, ".vxaudit.json"), []byte(existing), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(Options{Root: root, From: "gremlins", Config: ".vxaudit.json", Env: []string{}}); err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(readFile(t, filepath.Join(root, ".vxaudit.json")), &doc); err != nil {
		t.Fatal(err)
	}
	if doc["min_score"] != 0.95 || doc["max_survived"] != float64(3) || doc["fail_on"] == nil {
		t.Fatalf("existing gates lost: %v", doc)
	}
}

func TestExistingYAMLConfigKeepsGatesAndRunSection(t *testing.T) {
	root := copyTree(t, filepath.Join("testdata", "mixed"))
	existing := "run:\n  level: quick\n  jobs: 3\nmin_score: 0.95\nmax_survived: 3\nfail_on: [VXA100]\n"
	if err := os.WriteFile(filepath.Join(root, ".vxaudit.yaml"), []byte(existing), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(Options{Root: root, From: "gremlins", Env: []string{}}); err != nil {
		t.Fatal(err)
	}
	got := string(readFile(t, filepath.Join(root, ".vxaudit.yaml")))
	for _, want := range []string{"run:\n  jobs: 3\n  level: quick\n", "min_score: 0.95\n", "max_survived: 3\n", "fail_on:\n  - VXA100\n"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in\n%s", want, got)
		}
	}
	if _, err := policy.Load(filepath.Join(root, ".vxaudit.yaml")); err != nil {
		t.Fatalf("output does not load: %v\n%s", err, got)
	}
}

func TestNoPeerIsAnError(t *testing.T) {
	if _, err := Run(Options{Root: t.TempDir(), Env: []string{}}); err == nil {
		t.Fatal("empty repository migrated")
	}
	if _, err := Run(Options{Root: t.TempDir(), From: "mutant-x"}); err == nil {
		t.Fatal("unknown peer accepted")
	}
}

func TestConfigPathOutsideDefaultAddsPolicyFlag(t *testing.T) {
	res, root := runCase(t, "gorgon", "gorgon", Options{Config: "ci/policy.json"})
	if len(res.Commands) == 0 {
		t.Fatal("no commands")
	}
	for _, c := range res.Commands {
		if !strings.Contains(c, "-policy ci/policy.json") {
			t.Fatalf("command without -policy: %s", c)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "ci", "policy.json")); err != nil {
		t.Fatalf("config not written: %v", err)
	}
}

func TestEveryUnsupportedMappingIsAGap(t *testing.T) {
	res, _ := runCase(t, "mixed", "auto", Options{DryRun: true})
	want := map[string]bool{}
	for _, m := range res.Mappings {
		if m.Status == Unsupported {
			want[m.Peer+"|"+m.Setting] = true
		}
	}
	if len(res.Gaps) != len(want) {
		t.Fatalf("gaps = %d, unsupported mappings = %d", len(res.Gaps), len(want))
	}
	for _, g := range res.Gaps {
		if g.Reason == "" || !want[g.Peer+"|"+g.Setting] {
			t.Fatalf("bad gap %+v", g)
		}
	}
}

func TestUserFacingTextUsesTheToolConstant(t *testing.T) {
	res, _ := runCase(t, "mixed", "auto", Options{DryRun: true})
	out := string(textOf(t, res, true))
	if !strings.HasPrefix(out, Tool+" migrate:") {
		t.Fatalf("header does not use Tool: %q", out[:40])
	}
	for _, c := range res.Commands {
		if !strings.HasPrefix(c, Tool+" ") {
			t.Fatalf("command does not use Tool: %q", c)
		}
	}
}

func TestDefaultOperatorsCoverPeerDefaults(t *testing.T) {
	want := map[string]bool{}
	for _, op := range gremlinsOps {
		if op.enabled && op.class != "" {
			want[op.class] = true
		}
	}
	for _, cat := range gorgonCategories {
		for _, op := range cat.ops {
			for _, c := range strings.Split(op.class, ",") {
				want[c] = true
			}
		}
	}
	got, err := engine.ParseOperators(engine.DefaultOperators)
	if err != nil {
		t.Fatal(err)
	}
	for c := range want {
		if !got[c] {
			t.Errorf("default operators miss %q, which a peer enables by default", c)
		}
	}
	for c := range got {
		if !want[c] {
			t.Errorf("default operators hold %q, which no peer default maps to", c)
		}
	}
}
