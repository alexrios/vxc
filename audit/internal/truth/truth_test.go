package truth

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/versatile-sh/vxc/audit/internal/golist"
	"github.com/versatile-sh/vxc/audit/internal/mutate"
	"github.com/versatile-sh/vxc/audit/internal/smell"
	"github.com/versatile-sh/vxc/audit/report"
)

func writeFile(path, content string) error {
	return os.WriteFile(path, []byte(content), 0o644)
}

func TestGate(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and mutates the corpus")
	}
	t.Setenv("GOWORK", "off")
	root, err := filepath.Abs("testdata/corpus")
	if err != nil {
		t.Fatal(err)
	}
	labels, err := LoadLabels("testdata/labels.json")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	pkgs, err := golist.Load(ctx, root, []string{"./..."})
	if err != nil {
		t.Fatal(err)
	}
	findings, err := smell.Check(root, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	mut, err := mutate.Run(ctx, mutate.Options{Root: root, Jobs: 2, Matrix: true, Selection: "cover", Arid: true, Verdict: mutate.VerdictVotes}, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	scores := Score(labels, &report.Report{Findings: findings, Mutation: mut})
	t.Logf("accuracy against the labelled corpus\n%s", scores.Table())
	for _, f := range scores.Failures() {
		t.Error(f)
	}
}
