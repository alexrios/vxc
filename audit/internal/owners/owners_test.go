package owners

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/audit/report"
)

const sample = `# comment
*       @global-owner1 @global-owner2
*.js    @js-owner #This is an inline comment.
*.go    docs@example.com
**/logs @logs-owner
/build/logs/ @doctocat
/docs/ @doctocat
docs/*  docs@example.com
apps/ @octocat
/apps/github
/space\ dir/ @spacer
\#hash @hasher
`

func TestOwnersGitHubExamples(t *testing.T) {
	rules, err := Parse(strings.NewReader(sample))
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		path string
		want []string
	}{
		{"README.md", []string{"@global-owner1", "@global-owner2"}},
		{"src/app.js", []string{"@js-owner"}},
		{"src/main.go", []string{"docs@example.com"}},
		{"build/logs/out.txt", []string{"@doctocat"}},
		{"build/logs/deep/out.txt", []string{"@doctocat"}},
		{"other/build/logs/out.txt", []string{"@logs-owner"}},
		{"docs/getting-started.md", []string{"docs@example.com"}},
		{"docs/build-app/troubleshooting.md", []string{"@doctocat"}},
		{"deeply/nested/apps/x.txt", []string{"@octocat"}},
		{"deeply/nested/logs/x.txt", []string{"@logs-owner"}},
		{"apps/github/x.txt", nil},
		{"apps/other/x.txt", []string{"@octocat"}},
		{"space dir/f", []string{"@spacer"}},
		{"#hash", []string{"@hasher"}},
		{"./README.md", []string{"@global-owner1", "@global-owner2"}},
	}
	for _, c := range cases {
		if got := rules.Owners(c.path); !reflect.DeepEqual(got, c.want) {
			t.Errorf("Owners(%q) = %v, want %v", c.path, got, c.want)
		}
	}
}

func TestOwnersLastMatchWins(t *testing.T) {
	rules, _ := Parse(strings.NewReader("*.md @a\n*.md @b\n"))
	if got := rules.Owners("x.md"); !reflect.DeepEqual(got, []string{"@b"}) {
		t.Fatalf("got %v", got)
	}
}

func TestOwnersNoMatchAndUnsupported(t *testing.T) {
	rules, _ := Parse(strings.NewReader("!neg @a\n[ab].go @a\n/only.txt @c\n"))
	if got := rules.Owners("a.go"); got != nil {
		t.Fatalf("unsupported pattern matched: %v", got)
	}
	if got := rules.Owners("sub/only.txt"); got != nil {
		t.Fatalf("anchored pattern matched nested: %v", got)
	}
	if len(rules.Rules()) != 1 {
		t.Fatalf("rules = %d, want 1", len(rules.Rules()))
	}
}

func TestAssignFillsFindingsAndMutants(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".github"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".github", "CODEOWNERS"), []byte("*.go @all\n/pkg/a/ @team-a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := &report.Report{
		Findings: []report.Finding{{File: "pkg/a/x_test.go"}, {File: filepath.Join(root, "pkg/b/y.go")}, {File: "README"}},
		Mutation: &report.Mutation{Mutants: []report.Mutant{{File: "pkg/a/x.go"}}},
	}
	if err := Assign(root, r); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(r.Findings[0].Owners, []string{"@team-a"}) || !reflect.DeepEqual(r.Findings[1].Owners, []string{"@all"}) || r.Findings[2].Owners != nil {
		t.Fatalf("findings owners = %v %v %v", r.Findings[0].Owners, r.Findings[1].Owners, r.Findings[2].Owners)
	}
	if !reflect.DeepEqual(r.Mutation.Mutants[0].Owners, []string{"@team-a"}) {
		t.Fatalf("mutant owners = %v", r.Mutation.Mutants[0].Owners)
	}
}

func TestAssignLocationOrderAndMissing(t *testing.T) {
	root := t.TempDir()
	r := &report.Report{Findings: []report.Finding{{File: "a.go"}}}
	if err := Assign(root, r); err != nil || r.Findings[0].Owners != nil {
		t.Fatalf("missing file: err=%v owners=%v", err, r.Findings[0].Owners)
	}
	_ = os.MkdirAll(filepath.Join(root, "docs"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "docs", "CODEOWNERS"), []byte("* @docs\n"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "CODEOWNERS"), []byte("* @root\n"), 0o644)
	if err := Assign(root, r); err != nil || !reflect.DeepEqual(r.Findings[0].Owners, []string{"@root"}) {
		t.Fatalf("order: err=%v owners=%v", err, r.Findings[0].Owners)
	}
}
