package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/versatile-sh/vxc/kit/memory"
	"github.com/versatile-sh/vxc/kit/nolint"
	"github.com/versatile-sh/vxc/kit/port"
	"github.com/versatile-sh/vxc/kit/proc"
	"github.com/versatile-sh/vxc/lint/golang"
	"github.com/versatile-sh/vxc/lint/internal/fixapply"
	"github.com/versatile-sh/vxc/lint/typedapi"
)

func fixStandaloneNames() []string {
	return []string{"buildtag", "hostport", "inline"}
}

func fixModernizeNames() []string {
	return []string{
		"any",
		"atomictypes",
		"embedlit",
		"errorsastype",
		"forvar",
		"importcomment",
		"mapsloop",
		"minmax",
		"newexpr",
		"omitzero",
		"plusbuild",
		"rangeint",
		"reflecttypeassert",
		"reflecttypefor",
		"slicesbackward",
		"slicesclip",
		"slicescontains",
		"slicessort",
		"stditerators",
		"stringsbuilder",
		"stringscut",
		"stringscutprefix",
		"stringsseq",
		"testingcontext",
		"unsafefuncs",
		"waitgroupgo",
	}
}

func fixDefaultDisabledModernize() []string {
	return []string{"importcomment", "reflecttypeassert", "slicesclip"}
}

func fixAllAnalyzerNames() []string {
	standalone := fixStandaloneNames()
	mod := fixModernizeNames()
	out := make([]string, 0, len(standalone)+len(mod))
	out = append(out, standalone...)
	out = append(out, mod...)
	slices.Sort(out)
	return out
}

func resolveFixAnalyzers(flags map[string]bool) (typedNames []string, modernizeDisable []string, err error) {
	all := fixAllAnalyzerNames()
	keys := make([]string, 0, len(flags))
	for name := range flags {
		keys = append(keys, name)
	}
	slices.Sort(keys)
	anyEnabled := false
	for _, name := range keys {
		if _, ok := slices.BinarySearch(all, name); !ok {
			return nil, nil, fmt.Errorf("unknown fix analyzer %q", name)
		}
		if flags[name] {
			anyEnabled = true
		}
	}

	disabledDefault := fixDefaultDisabledModernize()
	selected := func(name string) bool {
		if anyEnabled {
			return flags[name]
		}
		if v, ok := flags[name]; ok && !v {
			return false
		}
		return !slices.Contains(disabledDefault, name)
	}

	for _, name := range fixStandaloneNames() {
		if selected(name) {
			typedNames = append(typedNames, name)
		}
	}

	modEnabled := false
	for _, name := range fixModernizeNames() {
		if selected(name) {
			modEnabled = true
		} else {
			modernizeDisable = append(modernizeDisable, name)
		}
	}
	if modEnabled {
		typedNames = append(typedNames, "modernize")
		slices.Sort(modernizeDisable)
	} else {
		modernizeDisable = nil
	}
	slices.Sort(typedNames)
	return typedNames, modernizeDisable, nil
}

// MainFix runs the vxc fix command line and returns its exit status: 0 clean, 1 diff non-empty, 2 error.
func (t Tool) MainFix(name string, args []string, out, errOut io.Writer) int {
	if len(args) == 1 && (args[0] == "-version" || args[0] == "--version") {
		fmt.Fprintln(out, name, Version())
		return 0
	}
	if _, err := memory.Apply(os.Getenv, memory.Config{}, DefaultMemory); err != nil {
		fmt.Fprintln(errOut, err)
		return 2
	}
	proc.Reap()
	err := t.Fix(args, out, errOut)
	switch {
	case err == nil:
		return 0
	case errors.Is(err, ErrFindings):
		return 1
	default:
		fmt.Fprintln(errOut, err)
		return 2
	}
}

// Fix runs the Go 1.27 cmd/fix native analyzer suite and applies suggested fixes, or writes -diff / -json output.
func (t Tool) Fix(args []string, out, errOut io.Writer) error {
	fs := flag.NewFlagSet("vxc fix", flag.ContinueOnError)
	fs.SetOutput(errOut)
	diffOnly := fs.Bool("diff", false, "print a unified diff instead of rewriting files")
	jsonOut := fs.Bool("json", false, "emit diagnostics and suggested fixes as JSON without rewriting files")
	maxPasses := fs.Int("max-passes", 1, "maximum fix convergence passes (1-10; forced to 1 with -diff)")
	tags := fs.String("tags", "", "comma-separated build tags")
	workers := fs.Int("workers", runtime.GOMAXPROCS(0), "parallel workers")
	cacheDir := fs.String("cache-dir", "", "directory of the vxc cache")
	noCache := fs.Bool("no-cache", false, "run without reading or writing the cache")
	typedEngine := fs.String("typed-engine", "", "where the typed analyzers run: auto, inprocess, subprocess, daemon")
	executable := fs.String("typed-executable", "", "path to the typed engine executable")
	daemon := fs.Bool("daemon", false, "same as -typed-engine daemon")
	loader := fs.String("loader", "kit", "how packages are listed: kit or go-list")
	ignoreNolint := fs.Bool("ignore-nolint", true, "ignore //nolint directives, matching go fix")

	allAnalyzers := fixAllAnalyzerNames()
	analyzerFlags := make(map[string]*bool, len(allAnalyzers))
	for _, name := range allAnalyzers {
		analyzerFlags[name] = fs.Bool(name, false, "enable "+name+" analyzer")
	}
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "usage: vxc fix [flags] [packages]")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if *diffOnly && *jsonOut {
		return errors.New("vxc fix: -diff and -json are mutually exclusive")
	}
	if *maxPasses < 1 || *maxPasses > 10 {
		return fmt.Errorf("vxc fix: -max-passes must be between 1 and 10, got %d", *maxPasses)
	}
	passes := *maxPasses
	if *diffOnly {
		passes = 1
	}

	explicit := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) {
		if ptr, ok := analyzerFlags[f.Name]; ok {
			explicit[f.Name] = *ptr
		}
	})
	typedNames, modernizeDisable, err := resolveFixAnalyzers(explicit)
	if err != nil {
		return err
	}
	if len(typedNames) == 0 {
		if *jsonOut {
			_, err := fmt.Fprintln(out, "{}")
			return err
		}
		return nil
	}

	place, err := choosePlacement(*typedEngine, *executable, *daemon, nil, os.Getenv)
	if err != nil {
		return err
	}
	if place.engine == "off" {
		return errors.New("vxc fix: cannot run with -typed-engine=off")
	}
	run, err := t.runner(place, errOut)
	if err != nil {
		return err
	}

	root, patterns, err := fixTarget(fs.Args())
	if err != nil {
		return err
	}

	var settings map[string]map[string]any
	if slices.Contains(typedNames, "modernize") && len(modernizeDisable) > 0 {
		settings = map[string]map[string]any{
			"modernize": {"disable": modernizeDisable},
		}
	}

	req := typedapi.Request{
		Root:         root,
		Cwd:          workdir(),
		Patterns:     patterns,
		Names:        typedNames,
		Loader:       *loader,
		CacheDir:     *cacheDir,
		NoCache:      *noCache,
		Tags:         splitList(*tags),
		Workers:      *workers,
		Environ:      os.Environ(),
		Settings:     settings,
		CollectFixes: true,
	}

	if *jsonOut {
		outcome, err := run(req)
		if err != nil {
			return err
		}
		if err := checkFixOutcome(outcome, errOut); err != nil {
			return err
		}
		suppressed := suppressedFixFindings(outcome.Findings, typedNames, *ignoreNolint)
		return writeFixJSON(out, outcome, suppressed)
	}

	if *diffOnly {
		outcome, err := run(req)
		if err != nil {
			return err
		}
		if err := checkFixOutcome(outcome, errOut); err != nil {
			return err
		}
		suppressed := suppressedFixFindings(outcome.Findings, typedNames, *ignoreNolint)
		selected := selectFirstFixes(outcome.Fixes, suppressed)
		rep, err := fixapply.Apply(fixapply.Input{
			Fixes:         selected,
			PkgNames:      outcome.PkgNames,
			FileHashes:    outcome.FileHashes,
			GeneratedMode: "strict",
			Diff:          true,
			ErrOut:        errOut,
		})
		if err != nil {
			return err
		}
		if len(rep.Diff) > 0 {
			if _, err := out.Write(rep.Diff); err != nil {
				return err
			}
			return ErrFindings
		}
		return nil
	}

	seenHashes := make(map[string]map[[32]byte]bool)
	for pass := 1; pass <= passes; pass++ {
		outcome, err := run(req)
		if err != nil {
			return err
		}
		if err := checkFixOutcome(outcome, errOut); err != nil {
			return err
		}
		suppressed := suppressedFixFindings(outcome.Findings, typedNames, *ignoreNolint)
		selected := selectFirstFixes(outcome.Fixes, suppressed)
		if len(selected) == 0 {
			return nil
		}
		for file, h := range outcome.FileHashes {
			clean := filepath.Clean(file)
			if seenHashes[clean] == nil {
				seenHashes[clean] = map[[32]byte]bool{h: true}
			} else {
				seenHashes[clean][h] = true
			}
		}
		rep, err := fixapply.Apply(fixapply.Input{
			Fixes:         selected,
			PkgNames:      outcome.PkgNames,
			FileHashes:    outcome.FileHashes,
			GeneratedMode: "strict",
			Diff:          false,
			ErrOut:        errOut,
		})
		if err != nil {
			return err
		}
		if len(rep.Changed) == 0 {
			return nil
		}
		oscillating := false
		for _, file := range rep.Changed {
			clean := filepath.Clean(file)
			nextHash := rep.FileHashes[file]
			if seenHashes[clean] == nil {
				seenHashes[clean] = make(map[[32]byte]bool)
			}
			if seenHashes[clean][nextHash] {
				fmt.Fprintf(errOut, "vxc fix: stopping after pass %d: oscillation detected in %s\n", pass, clean)
				oscillating = true
				break
			}
			seenHashes[clean][nextHash] = true
		}
		if oscillating {
			return nil
		}
	}
	return nil
}

func fixTarget(args []string) (string, []string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", nil, err
	}
	if len(args) == 0 {
		return cwd, []string{"./..."}, nil
	}
	if len(args) == 1 && filepath.IsAbs(args[0]) {
		raw := args[0]
		if dir, ok := strings.CutSuffix(raw, string(filepath.Separator)+"..."); ok {
			return filepath.Clean(dir), []string{"./..."}, nil
		}
		if info, err := os.Stat(raw); err == nil && info.IsDir() {
			return filepath.Clean(raw), []string{"./..."}, nil
		}
	}
	return cwd, args, nil
}

func checkFixOutcome(o typedapi.Outcome, errOut io.Writer) error {
	if o.CacheErr != "" {
		fmt.Fprintln(errOut, "cache:", o.CacheErr)
	}
	if o.Panic != nil {
		return o.Panic
	}
	if len(o.Errors) > 0 {
		return errors.New(strings.Join(o.Errors, "\n"))
	}
	return nil
}

func suppressedFixFindings(findings []port.Finding, running []string, ignoreNolint bool) []bool {
	suppressed := make([]bool, len(findings))
	if ignoreNolint || len(findings) == 0 {
		return suppressed
	}
	type indexed struct {
		idx int
		f   port.Finding
	}
	byFile := make(map[string][]indexed)
	var order []string
	for i, f := range findings {
		file := f.Pos.Filename
		if _, ok := byFile[file]; !ok {
			order = append(order, file)
		}
		byFile[file] = append(byFile[file], indexed{idx: i, f: f})
	}
	for _, file := range order {
		src, err := os.ReadFile(filepath.Clean(file))
		if err != nil || !bytes.Contains(src, []byte("nolint")) {
			continue
		}
		if !nolint.Relevant(src, func(rule string) bool { return slices.Contains(running, rule) }) {
			continue
		}
		fset := token.NewFileSet()
		af, err := parser.ParseFile(fset, file, src, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil || af == nil {
			continue
		}
		idx := nolint.ParseSource(fset, af, src)
		items := byFile[file]
		list := make([]port.Finding, len(items))
		for i, it := range items {
			list[i] = it.f
		}
		mask := idx.SuppressMask(list)
		for i, it := range items {
			if mask[i] {
				suppressed[it.idx] = true
			}
		}
	}
	return suppressed
}

func selectFirstFixes(fixes []port.FindingFix, suppressed []bool) []port.SuggestedFix {
	if len(fixes) == 0 {
		return nil
	}
	out := make([]port.SuggestedFix, 0, len(fixes))
	for _, ff := range fixes {
		if ff.Finding >= 0 && ff.Finding < len(suppressed) && suppressed[ff.Finding] {
			continue
		}
		if len(ff.Fixes) > 0 {
			out = append(out, ff.Fixes[0])
		}
	}
	return out
}

type fixJSONEdit struct {
	Filename string `json:"filename"`
	Start    int    `json:"start"`
	End      int    `json:"end"`
	New      string `json:"new"`
}

type fixJSONSuggestedFix struct {
	Message string        `json:"message"`
	Edits   []fixJSONEdit `json:"edits"`
}

type fixJSONDiagnostic struct {
	Posn           string                `json:"posn"`
	Message        string                `json:"message"`
	SuggestedFixes []fixJSONSuggestedFix `json:"suggested_fixes,omitempty"`
}

func writeFixJSON(out io.Writer, outcome typedapi.Outcome, suppressed []bool) error {
	fixesByFinding := make(map[int][]port.SuggestedFix, len(outcome.Fixes))
	for _, ff := range outcome.Fixes {
		fixesByFinding[ff.Finding] = ff.Fixes
	}
	modNames := fixModernizeNames()
	pkgCache := make(map[string]string)
	pkgPathFor := func(file string) string {
		dir := filepath.Clean(filepath.Dir(file))
		if p, ok := pkgCache[dir]; ok {
			return p
		}
		modRoot, modPath, err := golang.Locate(dir)
		res := dir
		if err == nil && modPath != "" {
			resolved := dir
			if realDir, rerr := filepath.EvalSymlinks(dir); rerr == nil {
				resolved = realDir
			}
			if rel, err := filepath.Rel(modRoot, resolved); err == nil && !strings.HasPrefix(rel, "..") {
				if rel == "." {
					res = modPath
				} else {
					res = path.Join(modPath, filepath.ToSlash(rel))
				}
			}
		}
		pkgCache[dir] = res
		return res
	}

	tree := make(map[string]map[string][]fixJSONDiagnostic)
	for i, f := range outcome.Findings {
		if f.IsRelated() || (i < len(suppressed) && suppressed[i]) {
			continue
		}
		analyzer := f.Rule
		msg := f.Message
		if analyzer == "modernize" {
			if sub, rest, ok := strings.Cut(msg, ": "); ok && slices.Contains(modNames, sub) {
				analyzer, msg = sub, rest
			}
		}
		diag := fixJSONDiagnostic{
			Posn:    fmt.Sprintf("%s:%d:%d", f.Pos.Filename, f.Pos.Line, f.Pos.Column),
			Message: msg,
		}
		if sfs := fixesByFinding[i]; len(sfs) > 0 {
			diag.SuggestedFixes = make([]fixJSONSuggestedFix, len(sfs))
			for j, sf := range sfs {
				edits := make([]fixJSONEdit, len(sf.Edits))
				for k, ed := range sf.Edits {
					edits[k] = fixJSONEdit{
						Filename: ed.File,
						Start:    ed.Start,
						End:      ed.End,
						New:      string(ed.NewText),
					}
				}
				diag.SuggestedFixes[j] = fixJSONSuggestedFix{Message: sf.Message, Edits: edits}
			}
		}
		pkgKey := pkgPathFor(f.Pos.Filename)
		if tree[pkgKey] == nil {
			tree[pkgKey] = make(map[string][]fixJSONDiagnostic)
		}
		tree[pkgKey][analyzer] = append(tree[pkgKey][analyzer], diag)
	}

	enc := json.NewEncoder(out)
	enc.SetIndent("", "\t")
	enc.SetEscapeHTML(false)
	return enc.Encode(tree)
}
