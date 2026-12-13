package breaking_test

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestArguments(t *testing.T) {
	table(t, []scenario{
		{name: "no argument lints the current directory", files: map[string]string{"m.go": undoc}, args: []string{"-rules", docRule}, exit: 1, stdout: []string{"m.go:3:6"}},
		{name: "no argument in a directory without Go files", files: map[string]string{"README": "x"}, args: []string{}, exit: 5, stderr: []string{"no go files to analyze"}},
		{name: "path that does not exist", files: map[string]string{"m.go": "package m\n"}, args: []string{"does/not/exist"}, exit: 2, stderr: []string{"stat does/not/exist", "no such file"}},
		{name: "path that is a single file lints that file", files: map[string]string{"m.go": undoc, "n.go": "package m\n\nfunc Other() {}\n"}, args: []string{"-rules", docRule, "m.go"}, exit: 1, stdout: []string{"m.go:3:6"}, absent: []string{"n.go"}},
		{name: "two paths that do not exist", files: map[string]string{"m.go": undoc}, args: []string{"a", "b"}, exit: 2, stderr: []string{"stat a", "no such file"}},
		{name: "flag without its value", files: map[string]string{"m.go": undoc}, args: []string{"-config"}, exit: 2, stderr: []string{"flag needs an argument"}},
		{name: "unknown flag", files: map[string]string{"m.go": undoc}, args: []string{"-nope", "."}, exit: 2, stderr: []string{"flag provided but not defined"}},
		{name: "workers below one", files: map[string]string{"m.go": undoc}, args: []string{"-workers", "0", "-rules", docRule, "."}, exit: 1, stdout: []string{"m.go:3:6"}},
		{name: "workers that is not a number", files: map[string]string{"m.go": undoc}, args: []string{"-workers", "many", "."}, exit: 2, stderr: []string{"invalid value"}},
		{name: "removed schedule flag", files: map[string]string{"m.go": undoc}, args: []string{"-schedule", "pool", "."}, exit: 2, stderr: []string{"flag provided but not defined: -schedule"}},
		{name: "unknown format", files: map[string]string{"m.go": undoc}, args: []string{"-format", "xml", "."}, exit: 2, stderr: []string{`unknown format "xml"`, "text, json, sarif, github"}},
		{name: "unknown rule", files: map[string]string{"m.go": undoc}, args: []string{"-rules", "nope", "."}, exit: 2, stderr: []string{`unknown rule "nope"`}},
		{name: "empty rule list means the enabled rules", files: map[string]string{"m.go": undoc, ".vxlint.yml": "rules: {}\n"}, args: []string{"-rules", "", "."}, exit: 1, stdout: []string{"m.go:3:6"}},
		{name: "help exits cleanly", files: map[string]string{"m.go": undoc}, args: []string{"-h"}, exit: 0, stderr: []string{"usage: vxlint"}},
		{name: "config and no-config together", files: map[string]string{"m.go": undoc}, args: []string{"-config", "x.yml", "-no-config", "."}, exit: 2, stderr: []string{"cannot be used together"}},
		{name: "unreadable format flag value with a space", files: map[string]string{"m.go": undoc}, args: []string{"-format", "json ", "."}, exit: 2, stderr: []string{"unknown format"}},
	})
}

func TestConfigFiles(t *testing.T) {
	cfg := func(name, body string, args ...string) scenario {
		return scenario{name: name, files: map[string]string{"m.go": undoc, ".vxlint.yml": body}, args: args, exit: 2, stderr: []string{".vxlint.yml:"}}
	}
	table(t, []scenario{
		cfg("tab indentation", "rules:\n\tdoc-comment: off\n", "."),
		cfg("unclosed bracket", "exclude: [\"a\"\n", "."),
		cfg("not a mapping", "- one\n- two\n", "."),
		cfg("scalar document", "hello\n", "."),
		cfg("unknown rule", "rules:\n  nope: off\n", "."),
		cfg("unknown top-level key", "rulez: {}\n", "."),
		cfg("unknown level", "rules:\n  doc-comment: loud\n", "."),
		cfg("level of the wrong type", "rules:\n  doc-comment: [error]\n", "."),
		cfg("override without files", "overrides:\n  - rules: {doc-comment: off}\n", "."),
		cfg("override files of the wrong type", "overrides:\n  - files: 3\n    rules: {doc-comment: off}\n", "."),
		cfg("option of the wrong type", "options:\n  layout:\n    forbidden-folders: 3\n", "."),
		cfg("unknown option block", "options:\n  nope: {}\n", "."),
		cfg("unknown option key", "options:\n  layout:\n    nope: 1\n", "."),
		cfg("bad regular expression in an option", "options:\n  forbid-call:\n    patterns: ['(']\n", "."),
		cfg("bad glob in exclude", "exclude: ['[']\n", "."),
		cfg("bad glob in an override", "overrides:\n  - files: ['[a']\n    rules: {doc-comment: off}\n", "."),
		cfg("full-parse of the wrong type", "full-parse: maybe\n", "."),
		{name: "empty config file is the defaults", files: map[string]string{"m.go": undoc, ".vxlint.yml": ""}, args: []string{"-rules", docRule, "."}, exit: 1, stdout: []string{"m.go:3:6"}},
		{name: "config of only comments is the defaults", files: map[string]string{"m.go": undoc, ".vxlint.yml": "# nothing\n"}, args: []string{"-rules", docRule, "."}, exit: 1, stdout: []string{"m.go:3:6"}},
		{name: "config naming a missing file", files: map[string]string{"m.go": undoc}, args: []string{"-config", "missing.yml", "."}, exit: 3, stderr: []string{"missing.yml", "no such file"}},
		{name: "config path that is a directory", files: map[string]string{"m.go": undoc, "cfg/x": "y"}, args: []string{"-config", "cfg", "."}, exit: 2, stderr: []string{"cfg"}},
		{name: "invalid config is ignored with -no-config", files: map[string]string{"m.go": undoc, ".vxlint.yml": "rules:\n\tbad\n"}, args: []string{"-no-config", "-rules", docRule, "."}, exit: 1, stdout: []string{"m.go:3:6"}},
		{name: "error line is the line of the problem", files: map[string]string{"m.go": undoc, ".vxlint.yml": "rules:\n  doc-comment: error\n  nope: off\n"}, args: []string{"."}, exit: 2, stderr: []string{`.vxlint.yml:3: unknown rule "nope"`}},
		{name: "every problem is listed", files: map[string]string{"m.go": undoc, ".vxlint.yml": "rules:\n  a: off\n  b: off\n"}, args: []string{"."}, exit: 2, stderr: []string{".vxlint.yml:2:", ".vxlint.yml:3:"}},
		{name: "legacy config warns and still applies", files: map[string]string{"m.go": undoc, ".gvlint.yml": "rules:\n  doc-comment: warn\n"}, args: []string{"-rules", docRule, "."}, exit: 0, stderr: []string{".gvlint.yml is deprecated", "warnings=1"}},
		{name: "new config wins over the legacy one", files: map[string]string{"m.go": undoc, ".vxlint.yml": "rules:\n  doc-comment: warn\n", ".gvlint.yml": "rules:\n  doc-comment: error\n"}, args: []string{"-rules", docRule, "."}, exit: 0, absent: []string{"deprecated"}},
		{name: "config with a huge exclude list", files: map[string]string{"m.go": undoc, ".vxlint.yml": "exclude:\n" + strings.Repeat("  - 'a/**/b/**/c/**/d'\n", 20000)}, args: []string{"-rules", docRule, "."}, exit: 1, stdout: []string{"m.go:3:6"}},
		{name: "config with a pathological glob", files: map[string]string{"m.go": undoc, ".vxlint.yml": "exclude: ['" + strings.Repeat("**/", 60) + "x']\n"}, args: []string{"-rules", docRule, "."}, exit: 1, stdout: []string{"m.go:3:6"}},
	})
}

func TestOutputFormats(t *testing.T) {
	files := map[string]string{"m.go": undoc}
	table(t, []scenario{
		{name: "json", files: files, args: []string{"-format", "json", "-rules", docRule, "."}, exit: 1, stdout: []string{`"rule": "doc-comment"`}},
		{name: "sarif", files: files, args: []string{"-format", "sarif", "-rules", docRule, "."}, exit: 1, stdout: []string{`"version": "2.1.0"`}},
		{name: "github", files: files, args: []string{"-format", "github", "-rules", docRule, "."}, exit: 1, stdout: []string{"::error file="}},
		{name: "json without findings is an empty array", files: map[string]string{"m.go": "package m\n"}, args: []string{"-format", "json", "."}, exit: 0, stdout: []string{"[]"}},
		{name: "count prints no findings", files: files, args: []string{"-count", "-rules", docRule, "."}, exit: 1, stderr: []string{"findings=1"}, absent: []string{"m.go:3:6"}},
		{name: "file name with odd characters", files: map[string]string{"a b,c%d.go": undoc}, args: []string{"-format", "github", "-rules", docRule, "."}, exit: 1, stdout: []string{"a b%2Cc%25d.go"}},
	})
}

func manyFindings(t *testing.T, n int) string {
	t.Helper()
	var b strings.Builder
	b.WriteString("package m\n")
	for i := range n {
		b.WriteString("\nfunc F" + strconv.Itoa(i) + "() {}\n")
	}
	return materialize(t, map[string]string{"go.mod": goMod, "m.go": b.String()})
}

func TestClosedStandardOutput(t *testing.T) {
	dir := manyFindings(t, 20000)
	cmd := exec.CommandContext(t.Context(), binary, "-rules", docRule, ".")
	cmd.Dir = dir
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if err := pipe.Close(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err == nil {
			t.Fatalf("exit 0 with the output closed; stderr: %s", stderr.String())
		}
	case <-time.After(30 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatal("vxlint hangs when standard output is closed")
	}
	if strings.Contains(stderr.String(), "goroutine ") {
		t.Fatalf("crashed on a closed output:\n%.600s", stderr.String())
	}
}

func TestInterruptMidRun(t *testing.T) {
	files := map[string]string{"go.mod": goMod}
	for i := range 3000 {
		files["p"+strconv.Itoa(i%50)+"/f"+strconv.Itoa(i)+".go"] = "package p\n\nvar X = " + strings.Repeat("1+", 2000) + "1\n"
	}
	dir := materialize(t, files)
	cmd := exec.CommandContext(t.Context(), binary, "-workers", "1", ".")
	cmd.Dir = dir
	cmd.Stdout = io.Discard
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(150 * time.Millisecond)
	if err := cmd.Process.Signal(syscall.SIGINT); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("exit 0 after an interrupt")
		}
	case <-time.After(20 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatal("vxlint ignores SIGINT")
	}
	if strings.Contains(stderr.String(), "goroutine ") {
		t.Fatalf("crashed on SIGINT:\n%.600s", stderr.String())
	}
}

func TestReadOnlyAndMissingHome(t *testing.T) {
	dir := materialize(t, map[string]string{"go.mod": goMod, "m.go": undoc})
	chmod(t, dir, 0o500)
	t.Cleanup(func() { chmod(t, dir, 0o700) })
	r := run(t, dir, []string{"HOME=/nonexistent", "GOCACHE=/nonexistent/cache", "GOFLAGS=-mod=mod"}, "-rules", docRule, ".")
	noCrash(t, r)
	if r.exit != 1 || !strings.Contains(r.stdout, "m.go:3:6") {
		t.Fatalf("read-only tree: exit=%d stdout=%q stderr=%q", r.exit, r.stdout, r.stderr)
	}
	if _, err := os.Stat(filepath.Join(dir, ".vxlint.yml")); err == nil {
		t.Fatal("vxlint wrote into the linted tree")
	}
}

func TestOutputThatCannotBeWritten(t *testing.T) {
	dir := manyFindings(t, 200)
	for name, redirect := range map[string]string{"full device": "> /dev/full"} {
		t.Run(name, func(t *testing.T) {
			cmd := exec.CommandContext(t.Context(), "sh", "-c", `"$0" -rules doc-comment . `+redirect, binary)
			cmd.Dir = dir
			var stderr strings.Builder
			cmd.Stderr = &stderr
			err := cmd.Run()
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 2 {
				t.Fatalf("err = %v, want exit 2", err)
			}
			if !strings.Contains(stderr.String(), "write") || strings.Contains(stderr.String(), "goroutine ") {
				t.Fatalf("stderr = %q, want a write error", stderr.String())
			}
		})
	}
}

func TestClosedDescriptorKeepsTheFindingsExitCode(t *testing.T) {
	dir := manyFindings(t, 10)
	cmd := exec.CommandContext(t.Context(), "sh", "-c", `"$0" -rules doc-comment . >&-`, binary)
	cmd.Dir = dir
	var exit *exec.ExitError
	if err := cmd.Run(); !errors.As(err, &exit) || exit.ExitCode() != 1 {
		t.Fatalf("err = %v, want exit 1: the Go runtime reopens a closed standard descriptor on /dev/null", err)
	}
}
