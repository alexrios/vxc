package mutate

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/engine"
)

func buildProgram(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module prog\n\ngo 1.21\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "prog")
	cmd := exec.Command("go", "build", "-o", bin, ".")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	return bin
}

func TestARunawayRecursionThatTheResidentCapCutsShortIsStillAFatalStackOverflowNotATimeout(t *testing.T) {
	eachSandbox(t, func(t *testing.T) {
		if testing.Short() {
			t.Skip("builds a program")
		}
		bin := buildProgram(t, "package main\n\nfunc f(n int) int { return f(n+1) + 1 }\n\nfunc main() { println(f(0)) }\n")
		res := runBinaryLimited(t.Context(), filepath.Dir(bin), childEnv(nil), time.Minute, 128<<20, bin)
		if res.TimedOut || !res.Failed {
			t.Fatalf("a stack overflow is a failing run: failed=%v timedOut=%v", res.Failed, res.TimedOut)
		}
	})
}

func TestAMemoryHogThatNeverOverflowsTheStackStaysCapped(t *testing.T) {
	eachSandbox(t, func(t *testing.T) {
		if testing.Short() {
			t.Skip("builds a program")
		}
		bin := buildProgram(t, "package main\n\nimport \"time\"\n\nfunc main() {\n\tb := make([]byte, 300<<20)\n\tfor i := range b {\n\t\tb[i] = 1\n\t}\n\ttime.Sleep(500 * time.Millisecond)\n\tprintln(len(b))\n}\n")
		res := runBinaryLimited(t.Context(), filepath.Dir(bin), childEnv(nil), time.Minute, 128<<20, bin)
		if !res.TimedOut || res.Failed {
			t.Fatalf("a memory hog over the cap stays a runaway: failed=%v timedOut=%v", res.Failed, res.TimedOut)
		}
	})
}

func buildBoundProgram(t *testing.T, body string, bound []byte) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string][]byte{
		"go.mod":                  []byte("module prog\n\ngo 1.21\n"),
		"main.go":                 []byte(body),
		engine.StackBoundFileName: bound,
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	bin := filepath.Join(dir, "prog")
	cmd := exec.Command("go", "build", "-o", bin, ".")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	return bin
}

func TestARunawayRecursionInAStackBoundBinaryDiesFatalAndIsConfirmedAtTheDefaultStackUnderTheMemoryCap(t *testing.T) {
	eachSandbox(t, func(t *testing.T) {
		if testing.Short() {
			t.Skip("builds a program")
		}
		bin := buildBoundProgram(t, "package main\n\nfunc f(n int) int { return f(n+1) + 1 }\n\nfunc main() { println(f(0)) }\n", engine.StackBoundSource("main"))
		var spawns int
		spawnHook = func(string, []string) { spawns++ }
		t.Cleanup(func() { spawnHook = nil })
		const limit = 256 << 20
		res := runStackBoundBinary(t.Context(), filepath.Dir(bin), childEnv(nil), time.Minute, limit, bin)
		if res.TimedOut || !res.Failed || !bytes.Contains(res.Out, []byte("goroutine stack exceeds")) {
			t.Fatalf("a bounded recursion is a fatal failing run: failed=%v timedOut=%v", res.Failed, res.TimedOut)
		}
		if spawns != 2 || res.RSS > limit {
			t.Fatalf("spawns=%d peak resident %d MiB for a %d MiB cap", spawns, res.RSS>>20, limit>>20)
		}
	})
}

func TestAHeapRunawayInAStackBoundBinaryIsCutOnceAtTheCap(t *testing.T) {
	eachSandbox(t, func(t *testing.T) {
		if testing.Short() {
			t.Skip("builds a program")
		}
		bin := buildBoundProgram(t, "package main\n\nfunc main() {\n\tvar keep [][]byte\n\tfor {\n\t\tb := make([]byte, 16<<20)\n\t\tfor i := range b {\n\t\t\tb[i] = 1\n\t\t}\n\t\tkeep = append(keep, b)\n\t}\n}\n", engine.StackBoundSource("main"))
		var spawns int
		spawnHook = func(string, []string) { spawns++ }
		t.Cleanup(func() { spawnHook = nil })
		const limit = 128 << 20
		res := runStackBoundBinary(t.Context(), filepath.Dir(bin), childEnv(nil), time.Minute, limit, bin)
		if !res.TimedOut || res.Failed || !res.Capped {
			t.Fatalf("a heap runaway stays capped: failed=%v timedOut=%v capped=%v", res.Failed, res.TimedOut, res.Capped)
		}
		if spawns != 1 || res.RSS > 4*limit {
			t.Fatalf("spawns=%d peak resident %d MiB for a %d MiB cap", spawns, res.RSS>>20, limit>>20)
		}
	})
}

func TestTheResidentCapIsThreeTimesTheBaselineAndNeverBelowTheFloor(t *testing.T) {
	var p pkgRun
	p.baseRSS = 248 << 20
	if got := p.residentLimit(); got != 3*(248<<20) || got > 768<<20 {
		t.Fatalf("cap for a 248 MiB baseline = %d MiB", got>>20)
	}
	p.baseRSS = 10 << 20
	if got := p.residentLimit(); got != residentFloor {
		t.Fatalf("cap for a tiny baseline = %d MiB, want the %d MiB floor", got>>20, residentFloor>>20)
	}
	p.opts.MemoryLimit = 100 << 20
	if got := p.residentLimit(); got != 100<<20 {
		t.Fatalf("an explicit limit wins: %d", got)
	}
}

const deepButFiniteProgram = "package main\n\nfunc f(n int) int {\n\tif n == 0 {\n\t\treturn 0\n\t}\n\treturn f(n-1) + 1\n}\n\nfunc main() { println(f(6000000)) }\n"

func countSpawns(t *testing.T) *int {
	t.Helper()
	n := new(int)
	spawnHook = func(string, []string) { *n++ }
	t.Cleanup(func() { spawnHook = nil })
	return n
}

func TestAMutantKilledOnlyByTheStackLimitIsRerunAtTheDefaultStackAndSurvivesWhenItFinishes(t *testing.T) {
	eachSandbox(t, func(t *testing.T) {
		if testing.Short() {
			t.Skip("builds a program")
		}
		bin := buildBoundProgram(t, deepButFiniteProgram, engine.StackBoundSource("main"))
		spawns := countSpawns(t)
		env := childEnv(nil, engine.MutantEnv+"=1")
		res := runStackBoundBinary(t.Context(), filepath.Dir(bin), env, time.Minute, 2<<30, bin)
		if res.Failed || res.TimedOut || !res.Rescued || res.StackKill {
			t.Fatalf("a finite deep recursion survives at the default stack: failed=%v timedOut=%v rescued=%v stackKill=%v out=%.200s", res.Failed, res.TimedOut, res.Rescued, res.StackKill, res.Out)
		}
		if *spawns != 2 {
			t.Fatalf("spawns = %d, want the bounded run and one default-stack rerun", *spawns)
		}
	})
}

func TestAnInfiniteRecursionStaysKilledAfterTheDefaultStackRerunUnderTheMemoryCap(t *testing.T) {
	eachSandbox(t, func(t *testing.T) {
		if testing.Short() {
			t.Skip("builds a program")
		}
		bin := buildBoundProgram(t, "package main\n\nfunc f(n int) int { return f(n+1) + 1 }\n\nfunc main() { println(f(0)) }\n", engine.StackBoundSource("main"))
		spawns := countSpawns(t)
		const limit = 256 << 20
		res := runStackBoundBinary(t.Context(), filepath.Dir(bin), childEnv(nil, engine.MutantEnv+"=1"), time.Minute, limit, bin)
		if !res.Failed || !res.StackKill || res.Rescued {
			t.Fatalf("infinite recursion stays a kill: failed=%v stackKill=%v rescued=%v", res.Failed, res.StackKill, res.Rescued)
		}
		if *spawns != 2 || res.RSS > limit {
			t.Fatalf("spawns=%d peak resident %d MiB", *spawns, res.RSS>>20)
		}
	})
}

func TestABaselineThatOverflowsTheStackLimitFallsBackToTheDefaultStackForThatPackage(t *testing.T) {
	eachSandbox(t, func(t *testing.T) {
		if testing.Short() {
			t.Skip("builds a program")
		}
		bin := buildBoundProgram(t, deepButFiniteProgram, engine.StackBoundSource("main"))
		dir := filepath.Dir(bin)
		t.Cleanup(func() { stackFallback.Delete(dir) })
		spawns := countSpawns(t)
		env := childEnv(nil, engine.MutantEnv+"=0")
		res := runBinary(t.Context(), dir, env, time.Minute, bin)
		if res.Failed || res.TimedOut || *spawns != 2 {
			t.Fatalf("the baseline reruns at the default stack: failed=%v spawns=%d", res.Failed, *spawns)
		}
		if _, ok := stackFallback.Load(dir); !ok {
			t.Fatal("the package did not fall back")
		}
		*spawns = 0
		again := runStackBoundBinary(t.Context(), dir, childEnv(nil, engine.MutantEnv+"=1"), time.Minute, 2<<30, bin)
		if again.Failed || again.Rescued || *spawns != 1 {
			t.Fatalf("a later run of the package starts at the default stack: failed=%v rescued=%v spawns=%d", again.Failed, again.Rescued, *spawns)
		}
	})
}
