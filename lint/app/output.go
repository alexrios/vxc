package app

import (
	"bytes"
	stdcmp "cmp"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/versatile-sh/vxc/kit/output"
	"github.com/versatile-sh/vxc/kit/port"
	"github.com/versatile-sh/vxc/lint/migrate"
)

var severityRank = []string{"low", "medium", "high", "warning", "error"}

var issueReporters = []string{"dupl", "errcheck", "gocognit", "goconst", "gocyclo", "gomoddirectives", "gomodguard", "gomodguard_v2", "gosec", "nolintlint", "promlinter", "revive", "unconvert", "unused"}

func runnerGroup(linter string) int {
	if slices.Contains(issueReporters, linter) {
		return 0
	}
	return 1
}

func severityCompare(a, b string) int {
	ia, ib := slices.Index(severityRank, a), slices.Index(severityRank, b)
	switch {
	case ia >= 0 && ib >= 0:
		return stdcmp.Compare(ia, ib)
	case ia >= 0:
		return 1
	case ib >= 0:
		return -1
	}
	return strings.Compare(a, b)
}

func golangciOrder(found []port.Finding, d *delegation, fs *flag.FlagSet) []port.Finding {
	if d == nil || formatGiven(fs) {
		return found
	}
	return golangciShown(found, d)
}

func golangciShown(found []port.Finding, d *delegation) []port.Finding {
	o := d.output
	base := baseDir(d)
	for i := range found {
		found[i].Pos.Filename = displayName(o, base, found[i].Pos.Filename)
	}
	if !o.Sorted {
		return found
	}
	linter := func(f *port.Finding) string { return linterOf(o, *f) }
	severity := d.severities(base)
	slices.SortStableFunc(found, func(a, b port.Finding) int {
		for _, key := range append(slices.Clone(o.SortOrder), "runner") {
			var c int
			switch key {
			case "file":
				c = stdcmp.Or(strings.Compare(a.Pos.Filename, b.Pos.Filename), stdcmp.Compare(a.Pos.Line, b.Pos.Line), stdcmp.Compare(a.Pos.Column, b.Pos.Column))
			case "linter":
				c = strings.Compare(linter(&a), linter(&b))
			case "severity":
				c = severityCompare(severity(a), severity(b))
			case "runner":
				la, lb := linter(&a), linter(&b)
				c = stdcmp.Or(stdcmp.Compare(runnerGroup(la), runnerGroup(lb)), strings.Compare(la, lb), strings.Compare(a.Pos.Filename, b.Pos.Filename), stdcmp.Compare(a.Pos.Line, b.Pos.Line), stdcmp.Compare(a.Pos.Column, b.Pos.Column))
			}
			if c != 0 {
				return c
			}
		}
		return 0
	})
	return found
}

func baseDir(d *delegation) string {
	base := d.base
	if base == "" {
		base = "."
	}
	if abs, err := filepath.Abs(base); err == nil {
		return abs
	}
	return base
}

func linterOf(o migrate.Output, f port.Finding) string {
	if l, ok := o.Linters[f.Rule]; ok {
		return l
	}
	return f.Rule
}

func writeGolangci(w io.Writer, shown []port.Finding, o migrate.Output, base string) error {
	opts := output.GolangciOptions{IssuedLines: o.IssuedLines, LinterName: o.LinterName, Stats: o.Stats, Colors: o.Colors && isTerminal(w), Linter: func(f port.Finding) string { return linterOf(o, f) }}
	return output.GolangciText(w, shown, opts, func(name string) ([]byte, error) {
		return readSource(sourcePath(o, base, name))
	})
}

func displayName(o migrate.Output, base, name string) string {
	abs, err := filepath.Abs(name)
	if err != nil {
		return name
	}
	if o.PathMode == "abs" {
		return abs
	}
	rel, err := filepath.Rel(base, abs)
	if err != nil {
		return name
	}
	if o.PathPrefix != "" {
		return filepath.Join(o.PathPrefix, rel)
	}
	return rel
}

func sourcePath(o migrate.Output, base, name string) string {
	switch {
	case o.PathMode == "abs":
		return name
	case o.PathPrefix != "":
		if rel, err := filepath.Rel(o.PathPrefix, name); err == nil {
			return filepath.Join(base, rel)
		}
		return name
	case filepath.IsAbs(name):
		return name
	}
	return filepath.Join(base, name)
}

func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	st, err := f.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}

func formatGiven(fs *flag.FlagSet) bool {
	given := false
	fs.Visit(func(f *flag.Flag) { given = given || f.Name == "format" })
	return given
}

func writeFindings(w, errOut io.Writer, format string, found []port.Finding, d *delegation, fs *flag.FlagSet) error {
	meta := outputMeta()
	if d == nil {
		return output.WriteWith(w, format, found, meta)
	}
	meta.Linter = ruleLinter(d)
	if !formatGiven(fs) {
		return writeConfigFormats(w, errOut, found, d, true)
	}
	if err := output.WriteWith(w, format, found, meta); err != nil {
		return err
	}
	return writeConfigFormats(w, errOut, golangciShown(slices.Clone(found), d), d, false)
}

func writeConfigFormats(w, errOut io.Writer, shown []port.Finding, d *delegation, stdout bool) error {
	o := d.output
	base := baseDir(d)
	var active []migrate.Format
	for _, f := range o.Formats {
		if f.Path != "" && (stdout || f.Path != "stdout") && (f.Name == "text" || slices.Contains(output.GolangciFormats, f.Name)) {
			active = append(active, f)
		}
	}
	if len(active) == 0 {
		if !stdout {
			return nil
		}
		return writeGolangci(w, shown, o, base)
	}
	slices.SortStableFunc(active, func(a, b migrate.Format) int {
		return stdcmp.Compare(printerRank(a.Name), printerRank(b.Name))
	})
	issues := golangciIssues(shown, d, base)
	enabled := append([]string{"typecheck"}, d.peerLinters...)
	lines := o
	lines.Stats = false
	for _, f := range active {
		dst, closer, err := formatWriter(w, errOut, base, f.Path)
		if err != nil {
			return fmt.Errorf("can't create output for %s: %w", f.Path, err)
		}
		if f.Name == "text" {
			err = writeGolangci(dst, shown, lines, base)
		} else {
			err = output.WriteGolangciFormat(dst, f.Name, issues, output.GolangciFormatOptions{Enabled: enabled, HideLinterName: f.HideLinterName, Extended: f.Extended})
		}
		if closer != nil {
			err = errors.Join(err, closer())
		}
		if err != nil {
			return err
		}
	}
	if o.Stats && stdout {
		return output.GolangciSummary(w, shown, func(f port.Finding) string { return linterOf(o, f) })
	}
	return nil
}

var printerOrder = []string{"text", "json", "tab", "checkstyle", "code-climate", "junit-xml", "teamcity", "sarif"}

func printerRank(name string) int {
	if i := slices.Index(printerOrder, name); i >= 0 {
		return i
	}
	return len(printerOrder)
}

func formatWriter(stdout, stderr io.Writer, base, path string) (io.Writer, func() error, error) {
	switch path {
	case "stdout":
		return stdout, nil, nil
	case "stderr":
		return stderr, nil, nil
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(base, path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return nil, nil, err
	}
	f, err := os.Create(filepath.Clean(path))
	if err != nil {
		return nil, nil, err
	}
	return f, f.Close, nil
}

func golangciIssues(shown []port.Finding, d *delegation, base string) []output.GolangciIssue {
	o := d.output
	severity := d.severities(base)
	sources := map[string][]byte{}
	read := func(name string) ([]byte, error) {
		src, seen := sources[name]
		if !seen {
			src, _ = readSource(sourcePath(o, base, name))
			sources[name] = src
		}
		if src == nil {
			return nil, os.ErrNotExist
		}
		return src, nil
	}
	lines := output.GolangciSource(read)
	out := make([]output.GolangciIssue, 0, len(shown))
	for _, f := range shown {
		name := f.Pos.Filename
		src, _ := read(name)
		linter := linterOf(o, f)
		offset := sourceOffset(src, f.Pos.Line, f.Pos.Column)
		switch {
		case f.Pos.Column == 0 || linter == "gosec":
			offset = 0
		case offset < 0:
			offset = f.Pos.Offset
		}
		out = append(out, output.GolangciIssue{Linter: linter, Text: f.Message, Severity: severity(f), Sources: lines(f), File: name, Line: f.Pos.Line, Column: f.Pos.Column, Offset: offset, Lines: f.Lines})
	}
	return out
}

func sourceOffset(src []byte, line, column int) int {
	if line < 1 || src == nil {
		return -1
	}
	off := 0
	for n := 1; n < line; n++ {
		i := bytes.IndexByte(src[off:], '\n')
		if i < 0 {
			return -1
		}
		off += i + 1
	}
	return off + max(column, 1) - 1
}

func ruleLinter(d *delegation) func(string) string {
	if d == nil {
		return nil
	}
	return func(rule string) string { return linterOf(d.output, port.Finding{Rule: rule}) }
}
