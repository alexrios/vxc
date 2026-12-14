package gocache

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"slices"
	"strings"
)

type listed struct {
	ImportPath   string
	Name         string
	Dir          string
	Goroot       bool
	Standard     bool
	ForTest      string
	Module       *Module
	GoFiles      []string
	CgoFiles     []string
	CFiles       []string
	CXXFiles     []string
	FFiles       []string
	MFiles       []string
	HFiles       []string
	SFiles       []string
	SysoFiles    []string
	SwigFiles    []string
	SwigCXXFiles []string
	EmbedFiles   []string
	CgoCPPFLAGS  []string
	CgoCFLAGS    []string
	CgoCXXFLAGS  []string
	CgoFFLAGS    []string
	CgoLDFLAGS   []string
	Imports      []string
	ImportMap    map[string]string
	Error        *struct{ Err string }
}

const listFields = "ImportPath,Name,Dir,Goroot,Standard,ForTest,Module,GoFiles,CgoFiles,CFiles,CXXFiles,FFiles,MFiles,HFiles,SFiles,SysoFiles,SwigFiles,SwigCXXFiles,EmbedFiles,CgoCPPFLAGS,CgoCFLAGS,CgoCXXFLAGS,CgoFFLAGS,CgoLDFLAGS,Imports,ImportMap,Error"

// ListPackages loads the package graph, test variants included, from go list.
func ListPackages(ctx context.Context, dir string, env []string, args ...string) ([]*Package, error) {
	cmd := exec.CommandContext(ctx, "go", append([]string{"list", "-e", "-buildvcs=false", "-test", "-deps", "-json=" + listFields}, args...)...)
	cmd.Dir, cmd.Env = dir, env
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go list: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return ParseList(bytes.NewReader(out))
}

// ParseList decodes go list -json output into packages.
func ParseList(r io.Reader) ([]*Package, error) {
	dec := json.NewDecoder(r)
	var out []*Package
	for {
		var l listed
		if err := dec.Decode(&l); err == io.EOF {
			return out, nil
		} else if err != nil {
			return nil, err
		}
		out = append(out, l.toPackage())
	}
}

func (l *listed) toPackage() *Package {
	plain := plainPath(l.ImportPath)
	p := &Package{
		ID: l.ImportPath, ImportPath: plain, Dir: l.Dir, Goroot: l.Goroot, Standard: l.Standard, Module: l.Module,
		GoFiles: l.GoFiles, CgoFiles: l.CgoFiles, CFiles: l.CFiles, CXXFiles: l.CXXFiles, FFiles: l.FFiles, MFiles: l.MFiles,
		HFiles: l.HFiles, SFiles: l.SFiles, SysoFiles: l.SysoFiles, SwigFiles: l.SwigFiles, SwigCXXFiles: l.SwigCXXFiles, EmbedFiles: l.EmbedFiles,
		CgoCPPFLAGS: l.CgoCPPFLAGS, CgoCFLAGS: l.CgoCFLAGS, CgoCXXFLAGS: l.CgoCXXFLAGS, CgoFFLAGS: l.CgoFFLAGS, CgoLDFLAGS: l.CgoLDFLAGS,
	}
	p.ForceLibrary = l.ForTest != "" && !strings.HasSuffix(plain, "_test")
	for _, imp := range l.Imports {
		if m, ok := l.ImportMap[imp]; ok {
			imp = m
		}
		p.Imports = append(p.Imports, imp)
	}
	if len(l.CgoFiles) > 0 {
		add := func(path string) {
			if !slices.Contains(p.Imports, path) {
				p.Imports = append(p.Imports, path)
			}
		}
		add("unsafe")
		if !l.Standard || plain != "runtime/cgo" {
			add("runtime/cgo")
		}
		if !l.Standard || !cgoSyscallExclude[plain] {
			add("syscall")
		}
	}
	if strings.HasSuffix(plain, ".test") && l.ForTest == "" {
		p.Generated = true
	}
	return p
}

var cgoSyscallExclude = map[string]bool{"runtime/cgo": true, "runtime/race": true, "runtime/msan": true, "runtime/asan": true}
