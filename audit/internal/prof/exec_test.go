package prof

import (
	"os"
	"testing"
)

func TestExecReportsProcessCPUTimeNextToWall(t *testing.T) {
	res, err := Exec(t.Context(), RunSpec{Binary: os.Args[0], Dir: t.TempDir(), Run: "^TestNoSuchTestExists$"})
	if err != nil || !res.Passed {
		t.Fatalf("exec = %+v, %v", res, err)
	}
	if res.Wall <= 0 || res.CPU <= 0 {
		t.Errorf("wall = %v, cpu = %v, want both measured", res.Wall, res.CPU)
	}
}
