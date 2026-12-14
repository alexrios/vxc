package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
)

type peerMutation struct {
	ID        string `json:"id"`
	Type      string `json:"type"`
	Status    string `json:"status"`
	Line      int    `json:"line"`
	Column    int    `json:"column"`
	EndLine   int    `json:"end_line"`
	EndColumn int    `json:"end_column"`
}

func peerMutations(t *testing.T, raw []byte) []peerMutation {
	t.Helper()
	var doc struct {
		Files []struct {
			Mutations []peerMutation `json:"mutations"`
		} `json:"files"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	var out []peerMutation
	for _, f := range doc.Files {
		out = append(out, f.Mutations...)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func copyCompatFixture(t *testing.T) string {
	t.Helper()
	src, err := filepath.Abs(filepath.Join("..", "..", "internal", "compat", "testdata", "gremlins", "mini"))
	if err != nil {
		t.Fatal(err)
	}
	dst := t.TempDir()
	for _, name := range []string{"go.mod", "calc.go", "calc_test.go"} {
		data, err := os.ReadFile(filepath.Join(src, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dst, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dst
}

func TestGremlinsUnleashAgreesWithThePeerOnItsFixture(t *testing.T) {
	if testing.Short() {
		t.Skip("runs a mutation pass")
	}
	golden, err := filepath.Abs(filepath.Join("..", "..", "internal", "compat", "testdata", "gremlins", "g1.json"))
	if err != nil {
		t.Fatal(err)
	}
	dir := copyCompatFixture(t)
	t.Chdir(dir)
	out := filepath.Join(dir, "out.json")
	var stdout, stderr bytes.Buffer
	code := run([]string{"gremlins", "unleash", "--output", out, "--threshold-efficacy", "90"}, &stdout, &stderr)
	if code != 10 {
		t.Fatalf("exit %d, want gremlins' 10 for an efficacy below the threshold\nstdout:\n%s\nstderr:\n%s", code, stdout.String(), stderr.String())
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	g, w := peerMutations(t, got), peerMutations(t, want)
	if len(g) != len(w) {
		t.Fatalf("%d mutants, the peer found %d\n got %+v\nwant %+v", len(g), len(w), g, w)
	}
	for i := range w {
		if g[i] != w[i] {
			t.Errorf("mutant %s\n got %+v\nwant %+v", w[i].ID, g[i], w[i])
		}
	}
}

func TestNativeFindingsCarryWhatAnAgentNeedsToKillThem(t *testing.T) {
	if testing.Short() {
		t.Skip("runs a mutation pass")
	}
	t.Chdir(copyCompatFixture(t))
	var stdout, stderr bytes.Buffer
	if code := run([]string{"-mutate", "-format", "json", "-cache=", "./..."}, &stdout, &stderr); code != 0 && code != 1 {
		t.Fatalf("exit %d\n%s", code, stderr.String())
	}
	var doc struct {
		Mutation struct {
			Mutants []struct {
				File        string   `json:"file"`
				Line        int      `json:"line"`
				Status      string   `json:"status"`
				Original    string   `json:"original"`
				Replacement string   `json:"replacement"`
				Covering    []string `json:"covering"`
				Fix         *struct {
					Prompt        string `json:"prompt"`
					SuggestedTest string `json:"suggested_test"`
				} `json:"fix"`
			} `json:"mutants"`
		} `json:"mutation"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	open := 0
	for _, m := range doc.Mutation.Mutants {
		if m.Status != "survived" && m.Status != "not_covered" {
			continue
		}
		open++
		if m.File == "" || m.Line == 0 || m.Original == "" || m.Replacement == "" {
			t.Errorf("%s mutant lacks its location or its mutated code: %+v", m.Status, m)
		}
		if m.Fix == nil || m.Fix.Prompt == "" || m.Fix.SuggestedTest == "" {
			t.Errorf("%s mutant at %s:%d has no suggested test: %+v", m.Status, m.File, m.Line, m.Fix)
		}
		if m.Status == "survived" && len(m.Covering) == 0 {
			t.Errorf("survivor at %s:%d does not name the tests that survived it", m.File, m.Line)
		}
	}
	if open == 0 {
		t.Fatal("the fixture has open mutants and none was reported")
	}
}

func gitFixture(t *testing.T) string {
	t.Helper()
	dir := copyCompatFixture(t)
	git := func(args ...string) {
		cmd := exec.Command("git", append([]string{"-c", "user.email=a@b", "-c", "user.name=a"}, args...)...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-q", ".")
	git("add", "-A")
	git("commit", "-qm", "init")
	files := map[string]string{
		"extra.go":      "package mini\n\nfunc Extra(a int) int {\n\treturn a + 1\n}\n",
		"extra_test.go": "package mini\n\nimport \"testing\"\n\nfunc TestExtra(t *testing.T) {\n\t_ = Extra(1)\n}\n",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git("add", "-A")
	git("commit", "-qm", "extra")
	return dir
}

func TestGremlinsDiffTestsOnlyChangedLinesAndSkipsTheRest(t *testing.T) {
	if testing.Short() {
		t.Skip("runs a mutation pass")
	}
	t.Chdir(gitFixture(t))
	var stdout, stderr bytes.Buffer
	code := run([]string{"gremlins", "unleash", "--diff", "HEAD~1"}, &stdout, &stderr)
	out := stdout.String()
	if code != 0 {
		t.Fatalf("exit %d\n%s\n%s", code, out, stderr.String())
	}
	for _, want := range []string{
		"Warning: --diff without --fail-on: the run can pass while changed mutants time out or error\nGathering files diff...\n",
		"       LIVED ARITHMETIC_BASE at extra.go:4:11 [extra.go:Extra:ARITHMETIC_BASE#1]\n",
		"     SKIPPED ARITHMETIC_BASE at calc.go:31:11 [calc.go:Untested:ARITHMETIC_BASE#1]\n",
		"Killed: 0, Lived: 1, Not covered: 0\nTimed out: 0, Not viable: 0, Skipped: 7, Errored: 0\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

func TestGremlinsDiffOutsideTheRunExitsTwenty(t *testing.T) {
	if testing.Short() {
		t.Skip("runs a mutation pass")
	}
	t.Chdir(gitFixture(t))
	var stdout, stderr bytes.Buffer
	code := run([]string{"gremlins", "unleash", "--diff", "HEAD~1", "-E", "extra"}, &stdout, &stderr)
	if code != 20 {
		t.Fatalf("exit %d, want 20 when the diff changed Go files none of which is in the run\n%s\n%s", code, stdout.String(), stderr.String())
	}
}

func TestGremlinsMutantRunsOnlyThatMutant(t *testing.T) {
	if testing.Short() {
		t.Skip("runs a mutation pass")
	}
	t.Chdir(copyCompatFixture(t))
	var stdout, stderr bytes.Buffer
	code := run([]string{"gremlins", "unleash", "--mutant", "calc.go:Clamp:CONDITIONALS_BOUNDARY#1"}, &stdout, &stderr)
	want := "Starting...\n       LIVED CONDITIONALS_BOUNDARY at calc.go:4:7 [calc.go:Clamp:CONDITIONALS_BOUNDARY#1]\n\nMutation testing completed in"
	if code != 13 || !strings.HasPrefix(stdout.String(), want) || !strings.Contains(stderr.String(), "ERROR: a mutant lived") {
		t.Fatalf("exit %d\nstdout:\n%s\nstderr:\n%s", code, stdout.String(), stderr.String())
	}
}

func TestDryRunListsMutantsWithoutRunningAnyTest(t *testing.T) {
	if testing.Short() {
		t.Skip("runs a mutation pass")
	}
	dir := copyCompatFixture(t)
	t.Chdir(dir)
	marker := filepath.Join(dir, "ran")
	test := "package mini\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc TestMarker(t *testing.T) {\n\tif os.Getenv(\"VXAUDIT_MUTANT\") != \"\" {\n\t\t_ = os.WriteFile(\"" + marker + "\", nil, 0o644)\n\t}\n}\n"
	if err := os.WriteFile(filepath.Join(dir, "marker_test.go"), []byte(test), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := run([]string{"gremlins", "unleash", "--dry-run"}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d\n%s\n%s", code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "RUNNABLE CONDITIONALS_BOUNDARY at calc.go:4:7") || !strings.Contains(stdout.String(), "NOT COVERED ARITHMETIC_BASE at calc.go:31:11") {
		t.Fatalf("dry run output:\n%s", stdout.String())
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("a mutant ran a test during a dry run")
	}
}

func TestGoMutestingListFilesAndMatchFollowThePeer(t *testing.T) {
	if testing.Short() {
		t.Skip("runs a mutation pass")
	}
	t.Chdir(copyCompatFixture(t))
	var stdout, stderr bytes.Buffer
	if code := run([]string{"go-mutesting", "--list-files", "./..."}, &stdout, &stderr); code != 0 || stdout.String() != "calc.go\n" {
		t.Fatalf("list-files exit %d: %q", code, stdout.String())
	}
	stdout.Reset()
	if code := run([]string{"go-mutesting", "--match", "Clamp", "./..."}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d\n%s", code, stderr.String())
	}
	out := stdout.String()
	if strings.Contains(out, "func Sum") || strings.Contains(out, "a * b") || !strings.Contains(out, "if x <= lo {") {
		t.Fatalf("--match Clamp mutated other functions:\n%s", out)
	}
}

func TestGoMutestingPrintASTUsesThePeerTreeFormat(t *testing.T) {
	t.Chdir(copyCompatFixture(t))
	var stdout, stderr bytes.Buffer
	if code := run([]string{"go-mutesting", "--print-ast", "./..."}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d\n%s", code, stderr.String())
	}
	lines := strings.Split(stdout.String(), "\n")
	if lines[0] != "calc.go" {
		t.Fatalf("first line %q", lines[0])
	}
	re := regexp.MustCompile(`^\t+\(0x[0-9a-f]+\)&ast\.\w+\{`)
	if !re.MatchString(lines[1]) || !strings.Contains(lines[1], "&ast.File{") || !strings.HasPrefix(lines[1], "\t(") {
		t.Fatalf("root node line %q", lines[1])
	}
	if !strings.Contains(stdout.String(), "\n\t\t(0x") || !strings.HasSuffix(stdout.String(), "\n\n") {
		t.Fatalf("nesting or trailing blank line missing:\n%.400s", stdout.String())
	}
}

func TestGorgonFiltersDropMutantsBeforeTheyRun(t *testing.T) {
	if testing.Short() {
		t.Skip("runs a mutation pass")
	}
	dir := copyCompatFixture(t)
	t.Chdir(dir)
	cfg := "dir_rules:\n  - dir: .\n    whitelist:\n      - arithmetic_flip\nskip_func:\n  - calc.go:Untested\n"
	if err := os.WriteFile(filepath.Join(dir, "gorgon.yml"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := run([]string{"gorgon", "-config", "gorgon.yml", "-show-survived", "."}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d\n%s", code, stderr.String())
	}
	for _, line := range strings.Split(stdout.String(), "\n") {
		if strings.HasPrefix(line, "- survived") && !strings.Contains(line, "arithmetic_flip") {
			t.Fatalf("dir_rules whitelist let %q through", line)
		}
	}
	if strings.Contains(stdout.String(), "calc.go:31") {
		t.Fatalf("skip_func kept a mutant of Untested:\n%s", stdout.String())
	}
}

func TestGorgonOperatorSelectionProducesExactlyThePeerMutantSet(t *testing.T) {
	if testing.Short() {
		t.Skip("runs a mutation pass")
	}
	dir := t.TempDir()
	files := map[string]string{
		"go.mod":      "module ops\n\ngo 1.24\n",
		"ops.go":      "package ops\n\nfunc Mod(a, b int) int { return a % b }\n\nfunc And(a, b int) int { return a & b }\n\nfunc Xor(a, b int) int { return a ^ b }\n\nfunc Shl(a int, n uint) int { return a << n }\n\nfunc Plus(a int) int { return +a }\n\nfunc Minus(a int) int { return -a }\n\nfunc Add(a, b int) int { return a + b }\n",
		"ops_test.go": "package ops\n\nimport \"testing\"\n\nfunc TestOps(t *testing.T) {\n\tif Mod(7, 4) != 3 || And(6, 3) != 2 || Xor(6, 3) != 5 || Shl(1, 3) != 8 || Plus(2) != 2 || Minus(2) != -2 || Add(1, 2) != 3 {\n\t\tt.Fatal(\"ops\")\n\t}\n}\n",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
	cases := []struct {
		operator string
		want     []string
	}{
		{"binary_math", []string{"ops.go:3", "ops.go:5", "ops.go:9"}},
		{"sign_toggle", []string{"ops.go:11", "ops.go:13"}},
		{"arithmetic_flip", []string{"ops.go:15"}},
	}
	for _, c := range cases {
		t.Run(c.operator, func(t *testing.T) {
			cfg := "operators:\n  - " + c.operator + "\nshow_killed: true\nshow_survived: true\n"
			if err := os.WriteFile("gorgon.yml", []byte(cfg), 0o644); err != nil {
				t.Fatal(err)
			}
			var stdout, stderr bytes.Buffer
			if code := run([]string{"gorgon", "-config", "gorgon.yml", "."}, &stdout, &stderr); code != 0 {
				t.Fatalf("exit %d\n%s", code, stderr.String())
			}
			var got []string
			for _, line := range strings.Split(stdout.String(), "\n") {
				if !strings.Contains(line, "("+c.operator+")") && !strings.Contains(line, "Operator: "+c.operator) {
					continue
				}
				if i := strings.Index(line, "ops.go:"); i >= 0 {
					got = append(got, strings.Join(strings.Split(line[i:], ":")[:2], ":"))
				}
			}
			sort.Strings(got)
			if !slices.Equal(got, c.want) {
				t.Fatalf("%s mutants %v, want %v\n%s", c.operator, got, c.want, stdout.String())
			}
			if n := strings.Count(stdout.String(), "("); n == 0 {
				t.Fatalf("no mutant lines:\n%s", stdout.String())
			}
		})
	}
}

func TestGorgonDefaultSetMatchesThePeerPositionsOnItsFixture(t *testing.T) {
	if testing.Short() {
		t.Skip("runs a mutation pass")
	}
	dir := copyCompatFixture(t)
	t.Chdir(dir)
	cfg := "operators:\n  - all\noutputs:\n  - json:r.json\n"
	if err := os.WriteFile(filepath.Join(dir, "g.yml"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := run([]string{"gorgon", "-config", "g.yml", "."}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d\n%s", code, stderr.String())
	}
	data, err := os.ReadFile(filepath.Join(dir, "r.json"))
	if err != nil {
		t.Fatal(err)
	}
	var rep struct {
		Mutants []struct {
			Operator string `json:"operator"`
			Line     int    `json:"line"`
			Column   int    `json:"column"`
		} `json:"mutants"`
	}
	if err := json.Unmarshal(data, &rep); err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, m := range rep.Mutants {
		got[m.Operator+":"+strconv.Itoa(m.Line)+":"+strconv.Itoa(m.Column)] = true
	}
	peer := []string{
		"variable_replacement:3:12", "variable_replacement:3:15", "variable_replacement:3:19", "if_condition_false:4:2", "if_condition_true:4:2",
		"variable_replacement:4:5", "boundary_value:4:7", "condition_negation:4:7", "variable_replacement:4:9", "variable_replacement:5:10",
		"if_condition_false:7:2", "if_condition_true:7:2", "variable_replacement:7:5", "boundary_value:7:7", "condition_negation:7:7",
		"variable_replacement:7:9", "variable_replacement:8:10", "variable_replacement:10:9", "loop_break_first:15:2", "loop_body_removal:15:2",
		"assignment_operator:16:9", "sign_toggle:22:9", "inc_dec_flip:26:3", "variable_replacement:30:15", "variable_replacement:30:18",
		"variable_replacement:31:9", "arithmetic_flip:31:11", "variable_replacement:31:13",
		"negate_condition:4:2", "negate_condition:7:2",
	}
	if len(got) != len(peer) {
		t.Errorf("got %d mutants, the peer generates %d", len(got), len(peer))
	}
	for _, key := range peer {
		if !got[key] {
			t.Errorf("peer mutant %s missing", key)
		}
	}
	for _, banned := range []string{"empty_body", "pointer_returns", "early_return_removal", "constant_replacement"} {
		for key := range got {
			if strings.HasPrefix(key, banned+":") {
				t.Errorf("Gorgon never generates %s here: %s", banned, key)
			}
		}
	}
}

func TestGremlinsReportsANestedModuleNotCoveredAsThePeerDoes(t *testing.T) {
	if testing.Short() {
		t.Skip("runs a mutation pass")
	}
	dir := copyCompatFixture(t)
	sub := filepath.Join(dir, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"go.mod":      "module example.com/sub\n\ngo 1.22\n",
		"sub.go":      "package sub\n\nfunc Max(a, b int) int {\n\tif a > b {\n\t\treturn a\n\t}\n\treturn b\n}\n",
		"sub_test.go": "package sub\n\nimport \"testing\"\n\nfunc TestMax(t *testing.T) {\n\tif Max(2, 1) != 2 || Max(1, 2) != 2 {\n\t\tt.Fatal(\"max\")\n\t}\n}\n",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(sub, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
	out := filepath.Join(dir, "out.json")
	var stdout, stderr bytes.Buffer
	run([]string{"gremlins", "unleash", "--output", out}, &stdout, &stderr)
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("%v\n%s", err, stderr.String())
	}
	var doc struct {
		Files []struct {
			Name      string         `json:"file_name"`
			Mutations []peerMutation `json:"mutations"`
		} `json:"files"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	nested, root := 0, 0
	for _, f := range doc.Files {
		for _, m := range f.Mutations {
			if strings.HasPrefix(f.Name, "sub/") {
				nested++
				if m.Status != "NOT COVERED" {
					t.Errorf("nested module mutant %s is %s, the peer reports NOT COVERED", f.Name, m.Status)
				}
			} else {
				root++
			}
		}
	}
	if nested == 0 || root == 0 {
		t.Fatalf("nested rows %d, root rows %d: %s", nested, root, raw)
	}
}

func TestNestedModuleStatusFollowsEachPeer(t *testing.T) {
	for peer, ok := range map[string]bool{"gremlins": true, "gorgon": true, "go-mutesting": false} {
		if _, got := nestedModuleStatus(peer); got != ok {
			t.Errorf("%s: %v, want %v", peer, got, ok)
		}
	}
}
