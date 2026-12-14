package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/versatile-sh/vxc/audit/internal/compat"
	"github.com/versatile-sh/vxc/audit/internal/engine"
	"github.com/versatile-sh/vxc/audit/internal/migrate"
	"github.com/versatile-sh/vxc/audit/internal/mutate"
	"github.com/versatile-sh/vxc/audit/report"
)

const gremlinsUsage = "usage: vxaudit gremlins unleash [flags] [paths]\n\naliases of unleash: run, r\nflags and .gremlins.yaml keys are read as gremlins reads them; the report and exit codes are gremlins own\n"

func runGremlins(args []string, stdout, stderr io.Writer) int {
	global := 0
	for global < len(args) && strings.HasPrefix(args[global], "-") {
		global++
	}
	if global >= len(args) || args[global] == "help" {
		fmt.Fprint(stdout, gremlinsUsage)
		return 0
	}
	switch args[global] {
	case "unleash", "run", "r":
		rest := append([]string{"unleash"}, args[global+1:]...)
		args = append(append([]string{}, args[:global]...), rest...)
	default:
		fmt.Fprintf(stderr, "vxaudit gremlins: unknown command %q\n%s", args[global], gremlinsUsage)
		return 1
	}
	render := func(inv *migrate.Invocation, run *compat.Run) (int, error) {
		g, err := compat.ParseGremlins(inv.Settings)
		if err != nil {
			return 1, err
		}
		run.DryRun = g.DryRun
		return g.WriteGremlins(stdout, stderr, run), nil
	}
	quiet := func(inv *migrate.Invocation) bool {
		g, err := compat.ParseGremlins(inv.Settings)
		return err == nil && g.Silent
	}
	return runPeer("gremlins", args, stderr, render, quiet, selectGremlins)
}

func runGorgon(args []string, stdout, stderr io.Writer) int {
	render := func(inv *migrate.Invocation, run *compat.Run) (int, error) {
		g, err := compat.ParseGorgon(inv.Settings)
		if err != nil {
			return 1, err
		}
		return g.WriteGorgon(stdout, stderr, run), nil
	}
	return runPeer("gorgon", args, stderr, render, nil, selectGorgon)
}

func runMutesting(args []string, stdout, stderr io.Writer) int {
	if code, done := mutestingFiles(args, stdout, stderr); done {
		return code
	}
	for _, a := range args {
		if a == "--list-mutators" || a == "-list-mutators" {
			fmt.Fprintln(stdout, strings.Join(compat.MutestingList(), "\n"))
			return 0
		}
	}
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: vxaudit go-mutesting [flags] targets")
		return 1
	}
	render := func(inv *migrate.Invocation, run *compat.Run) (int, error) {
		return compat.ParseMutesting(inv.Settings).WriteMutesting(stdout, stderr, run), nil
	}
	return runPeer("go-mutesting", args, stderr, render, nil, selectMutesting)
}

type renderFunc func(inv *migrate.Invocation, run *compat.Run) (int, error)

type chooseFunc func(root string, inv *migrate.Invocation, listed func() (*compat.Run, error)) (*selection, error)

func runPeer(peer string, args []string, stderr io.Writer, render renderFunc, quiet func(*migrate.Invocation) bool, choose chooseFunc) int {
	root, err := os.Getwd()
	if err != nil {
		return fail(stderr, err)
	}
	home, _ := os.UserHomeDir()
	inv, err := migrate.Invoke(peer, args, migrate.InvokeOptions{Root: root, Home: home})
	if err != nil {
		fmt.Fprintf(stderr, "vxaudit %s: %v\n", peer, err)
		return 1
	}
	if quiet == nil || !quiet(inv) {
		for _, n := range inv.Notes() {
			fmt.Fprintf(stderr, "vxaudit: note: %s\n", n)
		}
	}
	native := inv.Native
	list := listsOnly(inv.Settings) || execVerdicts(peer, inv.Settings)
	var sel *selection
	if choose != nil {
		native = withoutFlag(native, "-since")
		listed := func() (*compat.Run, error) { return listRun(root, native, listFlag(peer), stderr) }
		if sel, err = choose(root, inv, listed); err != nil {
			fmt.Fprintf(stderr, "ERROR: %v\n", err)
			return 1
		}
	}
	if sel != nil {
		for _, k := range sel.only {
			native = append([]string{"-only", k}, native...)
		}
		if len(sel.only) == 0 {
			list = true
		}
		native = append([]string{"-cache="}, native...)
	}
	if list {
		native = append([]string{listFlag(peer)}, native...)
	}
	emitDir := os.Getenv("VXAUDIT_EMIT_DIR")
	if emitDir != "" {
		native = append([]string{"-emit-mutants", filepath.Join(emitDir, "src")}, native...)
	}
	scoped := slices.DeleteFunc(slices.Clone(withoutFlag(native, "-emit-mutants")), func(a string) bool { return a == listFlag(peer) })
	native = peerDefaults(native)
	opts, err := parseFlags(native, stderr)
	if err != nil {
		return fail(stderr, err)
	}
	var nested []compat.Mutant
	if status, ok := nestedModuleStatus(peer); ok && opts.modules == modulesAll && slices.Equal(opts.patterns, []string{"./..."}) {
		opts.modules = modulesRoot
		nested = nestedModuleMutants(root, scoped, peer, status, stderr)
	}
	sigCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	stopProfile, err := startProfiling(opts, stderr)
	if err != nil {
		return fail(stderr, err)
	}
	started := time.Now()
	rep, err := analyze(sigCtx, root, opts)
	stopProfile()
	if err != nil {
		return fail(stderr, err)
	}
	run := compatRun(root, rep, time.Since(started), sigCtx.Err() != nil)
	run.Mutants = append(run.Mutants, nested...)
	if sel == nil {
		addDropped(run, rep)
	}
	if sel != nil {
		applySelection(run, sel)
		run.Mutants = append(run.Mutants, sel.extra...)
	}
	code, err := render(inv, run)
	if emitDir != "" {
		writeEmitIndex(emitDir, run)
	}
	if err != nil {
		fmt.Fprintf(stderr, "vxaudit %s: %v\n", peer, err)
	}
	return code
}

func nestedModuleStatus(peer string) (compat.Status, bool) {
	switch peer {
	case "gremlins":
		return compat.NotCovered, true
	case "gorgon":
		return compat.Errored, true
	}
	return 0, false
}

func nestedModuleMutants(root string, native []string, peer string, status compat.Status, stderr io.Writer) []compat.Mutant {
	var out []compat.Mutant
	for _, dir := range nestedModules(root) {
		listed, err := listRun(dir, append([]string{"-modules", modulesRoot}, native...), listFlag(peer), stderr)
		if err != nil {
			fmt.Fprintf(stderr, "vxaudit: note: nested module %s not listed: %v\n", mustRel(root, dir), err)
			continue
		}
		rel := mustRel(root, dir)
		for _, m := range listed.Mutants {
			if m.Status == compat.NotViable {
				continue
			}
			m.File = rel + "/" + m.File
			m.Key = mutate.OnlyKey(m.File, m.Line, m.Column, m.Operator)
			m.Status, m.KilledBy, m.Covering, m.Wall, m.Error = status, nil, nil, 0, ""
			out = append(out, m)
		}
	}
	return out
}

func compatRun(root string, rep *report.Report, elapsed time.Duration, interrupted bool) *compat.Run {
	run := &compat.Run{Module: moduleName(root), Root: root, Elapsed: elapsed, Interrupted: interrupted}
	run.Source = func(file string) []byte {
		if !filepath.IsAbs(file) {
			file = filepath.Join(root, file)
		}
		data, _ := os.ReadFile(file)
		return data
	}
	if rep.Mutation == nil {
		return run
	}
	for _, p := range rep.Mutation.Packages {
		run.CoverElapsed += time.Duration(p.CoverMS) * time.Millisecond
	}
	for _, m := range rep.Mutation.Mutants {
		cm := compat.Mutant{
			File: m.File, Function: m.Function, Operator: m.Operator, Line: m.Line, Column: m.Column, Key: mutate.OnlyKey(m.File, m.Line, m.Column, m.Operator), Emit: mutate.EmitName(m.Key),
			Original: m.Original, Replacement: m.Replacement, Status: compatStatusOf(m),
			KilledBy: m.KilledBy, Covering: m.Covering, Wall: time.Duration(m.RunMS) * time.Millisecond,
			Error: compatError(compatStatusOf(m), m.Status),
		}
		if !compat.Locate(&cm) {
			cm.EndLine, cm.EndColumn = cm.Line, cm.Column+max(len(cm.Original), 1)
		}
		run.Mutants = append(run.Mutants, cm)
	}
	return run
}

func compatError(got compat.Status, s report.Status) string {
	if got == compat.Errored && (s == report.Nondeterministic || s == report.Unstable) {
		return "nondeterministic: the covering tests kill this mutant in only some runs"
	}
	return ""
}

func compatStatusOf(m report.Mutant) compat.Status {
	if (m.Status == report.Nondeterministic || m.Status == report.Unstable) && (len(m.KilledBy) > 0 || len(m.NondeterministicBy) > 0 || slices.Contains(m.Votes, report.Killed)) {
		return compat.Killed
	}
	return compatStatus(m.Status)
}

func compatStatus(s report.Status) compat.Status {
	switch s {
	case report.Killed:
		return compat.Killed
	case report.Survived:
		return compat.Lived
	case report.TimedOut:
		return compat.TimedOut
	case report.NotCovered:
		return compat.NotCovered
	case report.CompileError:
		return compat.NotViable
	case report.Skipped:
		return compat.Skipped
	}
	return compat.Errored
}

func moduleName(root string) string {
	data, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "module "); ok {
			return strings.Trim(strings.TrimSpace(rest), `"`)
		}
	}
	return ""
}

func listsOnly(set map[string][]string) bool {
	for _, k := range []string{"unleash.dry-run", "dry_run", "dry-run", "no-exec"} {
		v, ok := set[k]
		if !ok {
			continue
		}
		if len(v) == 0 {
			return true
		}
		if b, err := strconv.ParseBool(strings.TrimSpace(v[0])); err != nil || b {
			return true
		}
	}
	return false
}

func execVerdicts(peer string, set map[string][]string) bool {
	if peer != "go-mutesting" {
		return false
	}
	v := set["exec"]
	return len(v) > 0 && strings.TrimSpace(v[0]) != ""
}

func peerDefaults(args []string) []string {
	var defaults []string
	if len(withoutFlag(args, "-verdict")) == len(args) {
		defaults = append(defaults, "-verdict", "votes")
	}
	return append(defaults, append([]string{"-verify-standalone"}, args...)...)
}

func withoutFlag(args []string, name string) []string {
	var out []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == name {
			i++
			continue
		}
		if strings.HasPrefix(a, name+"=") {
			continue
		}
		out = append(out, a)
	}
	return out
}

func listFlag(peer string) string {
	if peer == "gremlins" {
		return "-list-mutants"
	}
	return "-enumerate"
}

func addDropped(run *compat.Run, rep *report.Report) {
	if rep.Mutation == nil {
		return
	}
	for _, d := range rep.Mutation.DroppedAt {
		cm := compat.Mutant{File: d.File, Operator: d.Operator, Line: d.Line, Column: d.Column, Original: d.Original, Replacement: d.Replacement, Status: compat.NotViable}
		if !compat.Locate(&cm) {
			cm.EndLine, cm.EndColumn = cm.Line, cm.Column+1
		}
		run.Mutants = append(run.Mutants, cm)
	}
}

func listRun(root string, native []string, flag string, stderr io.Writer) (*compat.Run, error) {
	opts, err := parseFlags(append([]string{flag}, native...), stderr)
	if err != nil {
		return nil, err
	}
	rep, err := analyze(context.Background(), root, opts)
	if err != nil {
		return nil, err
	}
	run := compatRun(root, rep, 0, false)
	addDropped(run, rep)
	return run, nil
}

func applySelection(run *compat.Run, sel *selection) {
	run.DiffRef, run.DiffEmpty, run.DiffUnmatched = sel.ref, sel.empty, sel.unmatched
	var kept []compat.Mutant
	for _, m := range run.Mutants {
		if sel.outside[mutantKey(m)] {
			if sel.dropOut {
				continue
			}
			m.Outside = true
			m.Status = compat.Skipped
		}
		kept = append(kept, m)
	}
	run.Mutants = kept
}

func writeEmitIndex(dir string, run *compat.Run) {
	var b strings.Builder
	for _, m := range run.Mutants {
		if m.Emit == "" {
			m.Emit = emitRename(dir, run, m)
		}
		if m.Emit == "" {
			continue
		}
		fmt.Fprintf(&b, "%s\t%s\t%d\t%d\t%s\t%d\n", m.Emit, filepath.Base(m.File), m.Line, m.Column, m.Type, m.Status)
	}
	_ = os.WriteFile(filepath.Join(dir, "index.tsv"), []byte(b.String()), 0o644)
}

func emitRename(dir string, run *compat.Run, m compat.Mutant) string {
	if m.Operator != "variable-replacement" || m.Original == "" || m.Replacement == "" || run.Source == nil {
		return ""
	}
	src := run.Source(m.File)
	off, line := 0, 1
	for line < m.Line && off < len(src) {
		if src[off] == '\n' {
			line++
		}
		off++
	}
	at := off + m.Column - 1
	if line != m.Line || at < 0 || at+len(m.Original) > len(src) || string(src[at:at+len(m.Original)]) != m.Original {
		return ""
	}
	out := append(append(append([]byte{}, src[:at]...), m.Replacement...), src[at+len(m.Original):]...)
	name := mutate.EmitName(mutate.OnlyKey(m.File, m.Line, m.Column, m.Operator))
	if engine.WriteFile(filepath.Join(dir, "src", name), out) != nil {
		return ""
	}
	return name
}
