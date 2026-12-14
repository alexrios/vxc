package action

import (
	"os"
	"strings"
	"testing"
)

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestShardActionAndMergeActionAgreeOnTheContract(t *testing.T) {
	shard, merge, example := read(t, "action.yml"), read(t, "merge/action.yml"), read(t, "examples/sharded.yml")
	for _, want := range []string{"-shard \"$SHARD\"", "-shard-history", "json=$out/report.json", "vxaudit-ci-shard-", "inputs.shard == ''"} {
		if !strings.Contains(shard, want) {
			t.Errorf("action.yml lacks %q", want)
		}
	}
	for _, want := range []string{"pattern: vxaudit-ci-shard-*", "vxaudit merge", "-history", "vxaudit-shards/*/report.json", "vxaudit-history-"} {
		if !strings.Contains(merge, want) {
			t.Errorf("merge/action.yml lacks %q", want)
		}
	}
	if !strings.Contains(shard, "vxaudit-history-${{ runner.os }}-") {
		t.Error("shards and merge must read the same history cache prefix")
	}
	for _, want := range []string{"shard: ${{ matrix.shard }}/4", "needs: shard", "action/merge@"} {
		if !strings.Contains(example, want) {
			t.Errorf("examples/sharded.yml lacks %q", want)
		}
	}
}
