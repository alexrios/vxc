package resultcache

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"golang.org/x/mod/modfile"
)

const (
	opOpenMod  = "openmod"
	opOpenSum  = "opensum"
	opStatKind = "statkind"
	opStatBody = "statbody"
	opRead     = "read"
	opLstat    = "lstat"
	opLinkKind = "linkkind"
)

// DescendantOp maps an operation a spawned process performed on name to the one that keys go.mod and go.sum by what they
// mean, not by their bytes or size, and any other path by its content and never by its times.
func DescendantOp(op, name string) string {
	switch path.Base(name) {
	case "go.mod":
		return descendantOp(op, opOpenMod)
	case "go.sum":
		return descendantOp(op, opOpenSum)
	}
	switch op {
	case "stat":
		return opStatBody
	case "open":
		return opRead
	}
	return op
}

func descendantOp(op, open string) string {
	switch op {
	case "open":
		return open
	case "stat":
		return opStatKind
	case opLstat:
		return opLinkKind
	}
	return op
}

func (s Results) hashModuleInput(in Input, p string) (string, bool, error) {
	switch in.Op {
	case opStatKind, opLinkKind:
		ask := os.Stat
		if in.Op == opLinkKind {
			ask = os.Lstat
		}
		info, err := ask(p)
		if err != nil {
			return missingOr(err)
		}
		link, err := linkText(p)
		return sum(kindOf(info.Mode()), fmt.Sprint(info.IsDir()), link).String(), true, err
	case opOpenMod, opOpenSum:
		b, err := os.ReadFile(filepath.Clean(p))
		if err != nil {
			return missingOr(err)
		}
		if in.Op == opOpenSum {
			return sum("gosum", canonicalSum(b)).String(), true, nil
		}
		return sum("gomod", canonicalMod(b)).String(), true, nil
	}
	return "", false, nil
}

func missingOr(err error) (string, bool, error) {
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		return "missing", true, nil
	}
	return "", true, err
}

func canonicalSum(b []byte) string {
	var out []string
	for line := range strings.SplitSeq(strings.ReplaceAll(string(b), "\r", ""), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, strings.Join(strings.Fields(line), " "))
		}
	}
	slices.Sort(out)
	return strings.Join(slices.Compact(out), "\n")
}

func canonicalMod(b []byte) string {
	f, err := modfile.Parse("go.mod", b, nil)
	if err != nil {
		return "raw " + string(b)
	}
	var out []string
	if f.Module != nil {
		out = append(out, "module "+f.Module.Mod.Path)
	}
	if f.Go != nil {
		out = append(out, "go "+f.Go.Version)
	}
	if f.Toolchain != nil {
		out = append(out, "toolchain "+f.Toolchain.Name)
	}
	for _, g := range f.Godebug {
		out = append(out, "godebug "+g.Key+"="+g.Value)
	}
	for _, r := range f.Require {
		out = append(out, fmt.Sprintf("require %s %s %t", r.Mod.Path, r.Mod.Version, r.Indirect))
	}
	for _, e := range f.Exclude {
		out = append(out, fmt.Sprintf("exclude %s %s", e.Mod.Path, e.Mod.Version))
	}
	for _, r := range f.Replace {
		out = append(out, fmt.Sprintf("replace %s %s => %s %s", r.Old.Path, r.Old.Version, r.New.Path, r.New.Version))
	}
	for _, r := range f.Retract {
		out = append(out, fmt.Sprintf("retract %s %s", r.Low, r.High))
	}
	for _, t := range f.Tool {
		out = append(out, "tool "+t.Path)
	}
	for _, i := range f.Ignore {
		out = append(out, "ignore "+i.Path)
	}
	slices.Sort(out)
	return strings.Join(out, "\n")
}
