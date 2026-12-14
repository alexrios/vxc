package replay

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type key struct {
	Package string
	Name    string
}

func (k key) String() string {
	return k.Package + "." + k.Name
}

type outcome struct {
	Failed      map[key]bool
	Passed      map[key]bool
	BuildFailed bool
}

type testEvent struct {
	Action  string `json:"Action"`
	Package string `json:"Package"`
	Test    string `json:"Test"`
	Output  string `json:"Output"`
}

func runTests(ctx context.Context, goDir string, pkgs []string) (outcome, error) {
	patterns := existingPatterns(goDir, pkgs)
	if len(patterns) == 0 {
		return parseOutcome(nil), nil
	}
	cmd := exec.CommandContext(ctx, "go", append([]string{"test", "-json", "-count=1"}, patterns...)...)
	cmd.Dir = goDir
	out, err := cmd.Output()
	var ee *exec.ExitError
	if err != nil && !errors.As(err, &ee) {
		return outcome{}, fmt.Errorf("go test in %s: %w", goDir, err)
	}
	if ee != nil && len(out) == 0 {
		return outcome{}, fmt.Errorf("go test in %s: %s", goDir, strings.TrimSpace(string(ee.Stderr)))
	}
	return parseOutcome(out), nil
}

func existingPatterns(goDir string, pkgs []string) []string {
	var out []string
	for _, p := range pkgs {
		if fi, err := os.Stat(filepath.Join(goDir, p)); err == nil && fi.IsDir() {
			out = append(out, p)
		}
	}
	return out
}

func parseOutcome(out []byte) outcome {
	o := outcome{Failed: map[key]bool{}, Passed: map[key]bool{}}
	for _, line := range bytes.Split(out, []byte("\n")) {
		var ev testEvent
		if json.Unmarshal(line, &ev) != nil {
			continue
		}
		if strings.Contains(ev.Output, "[build failed]") || strings.Contains(ev.Output, "[setup failed]") {
			o.BuildFailed = true
		}
		if ev.Test == "" || strings.Contains(ev.Test, "/") {
			continue
		}
		switch ev.Action {
		case "fail":
			o.Failed[key{ev.Package, ev.Test}] = true
		case "pass":
			o.Passed[key{ev.Package, ev.Test}] = true
		}
	}
	return o
}
