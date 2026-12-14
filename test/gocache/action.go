// Package gocache finds and stores compiled packages in GOCACHE under the keys the go command uses.
// It ports the compile action ID, the cache entry format and the build ID rewrite of go1.27.
package gocache

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Module is the module a package belongs to, as far as the action ID needs it.
type Module struct{ Path, Version, GoVersion string }

// Package is one node of the build graph with the fields the compile action ID reads.
// Imports lists dependency IDs in the order go feeds them to the hash.
type Package struct {
	ID         string
	ImportPath string
	Dir        string
	Goroot     bool
	Standard   bool
	Module     *Module

	GoFiles, CgoFiles, CFiles, CXXFiles, FFiles, MFiles, HFiles, SFiles, SysoFiles, SwigFiles, SwigCXXFiles, EmbedFiles []string

	CgoCPPFLAGS, CgoCFLAGS, CgoCXXFLAGS, CgoFFLAGS, CgoLDFLAGS []string

	Imports      []string
	ForceLibrary bool
	OmitDebug    bool
	Gcflags      []string
	Asmflags     []string
	Generated    bool
	// CoverMode marks a coverage-instrumented compile; such packages always miss and are never stored.
	CoverMode string
}

// Env holds the toolchain and platform facts shared by every action ID of one go environment.
type Env struct {
	GoVersion    string
	Goos, Goarch string
	ArchKey      string
	ArchVal      string
	GoExperiment string
	Trimpath     bool
	CompileID    string
	AsmID        string
	Magic        map[string]string
	Cgo          *CgoEnv
}

func (p *Package) usesCgo() bool {
	return len(p.CgoFiles)+len(p.SwigFiles)+len(p.SwigCXXFiles) > 0
}

func (p *Package) inputFiles() []string {
	return slices.Concat(p.GoFiles, p.CgoFiles, p.CFiles, p.CXXFiles, p.FFiles, p.MFiles, p.HFiles, p.SFiles, p.SysoFiles, p.SwigFiles, p.SwigCXXFiles, p.EmbedFiles)
}

// MissReason says why a package was not found in GOCACHE.
type MissReason string

const (
	// ReasonNoEntry means no action entry for the computed ID.
	ReasonNoEntry MissReason = "no cache entry"
	// ReasonBadOutput means entry found but its output file is gone or the wrong size.
	ReasonBadOutput MissReason = "cache output missing"
	// ReasonNoBuildID means output file carries no build ID matching the action.
	ReasonNoBuildID MissReason = "no build id in output"
	// ReasonDep means a dependency missed.
	ReasonDep MissReason = "dependency missed"
	// ReasonUnsupport means input this port does not model.
	ReasonUnsupport MissReason = "unsupported"
	// ReasonSourceRead means a source file could not be read.
	ReasonSourceRead MissReason = "source unreadable"
)

// Result is the outcome for one package: the keys, the cached file on a hit, the reason on a miss.
type Result struct {
	ActionID [hashSize]byte
	BuildID  string
	File     string
	Hit      bool
	Reason   MissReason
	Detail   string
	Preimage []string
}

// Resolver computes action IDs and looks packages up in, or stores them into, one GOCACHE.
type Resolver struct {
	// HashCache is a file that keeps source hashes across processes, keyed by path, mtime and size.
	HashCache string
	Cache     Cache
	Env       Env
	Trace     bool
	files     *fileHasher
}

// NewResolver returns a Resolver; now is the clock used to tell racily fresh sources.
func NewResolver(c Cache, env Env, now func() time.Time) *Resolver {
	return &Resolver{Cache: c, Env: env, files: newFileHasher(now)}
}

func (r *Resolver) actionID(ctx context.Context, p *Package, depBuildIDs []string) ([hashSize]byte, []string, error) {
	if p.CoverMode != "" {
		return [hashSize]byte{}, nil, errCover
	}
	var trace []string
	var tf func(string)
	if r.Trace {
		tf = func(s string) { trace = append(trace, s) }
	}
	h := newActionHash(r.Env.GoVersion, "build "+p.ImportPath, tf)
	env := r.Env
	h.printf("compile\n")
	if env.Trimpath {
		if p.Module != nil {
			h.printf("module %s@%s\n", p.Module.Path, p.Module.Version)
		}
	} else if !p.Goroot {
		h.printf("dir %s\n", p.Dir)
	}
	if p.Module != nil {
		h.printf("go %s\n", p.Module.GoVersion)
	}
	h.printf("goos %s goarch %s\n", env.Goos, env.Goarch)
	h.printf("import %q\n", p.ImportPath)
	h.printf("omitdebug %v standard %v local %v prefix %q\n", p.OmitDebug, p.Standard, false, "")
	if env.Trimpath {
		h.printf("trimpath\n")
	}
	if p.ForceLibrary {
		h.printf("forcelibrary\n")
	}
	if p.usesCgo() {
		if err := env.Cgo.write(ctx, h, p); err != nil {
			return [hashSize]byte{}, trace, err
		}
	}
	h.printf("compile %s %q %q\n", env.CompileID, []string(nil), p.Gcflags)
	if len(p.SFiles) > 0 {
		h.printf("asm %q %q %q\n", env.AsmID, []string(nil), p.Asmflags)
	}
	h.printf("%s=%s\n", env.ArchKey, env.ArchVal)
	if env.GoExperiment != "" {
		h.printf("GOEXPERIMENT=%q\n", env.GoExperiment)
	}
	for _, k := range []string{"GOCLOBBERDEADHASH", "GOSSAFUNC", "GOSSADIR", "GOCOMPILEDEBUG"} {
		if v := env.Magic[k]; v != "" {
			h.printf("magic %s=%s\n", k, v)
		}
	}
	for _, f := range p.inputFiles() {
		sum, err := r.files.sum(filepath.Join(p.Dir, f))
		if err != nil {
			return [hashSize]byte{}, trace, fmt.Errorf("%w: %s: %w", errSource, f, err)
		}
		h.printf("file %s %s\n", f, hashToString(sum))
	}
	for i, dep := range p.depPaths() {
		h.printf("import %s %s\n", plainPath(dep), contentID(depBuildIDs[i]))
	}
	return h.sum(), trace, nil
}

var errSource = errors.New("source unreadable")

var errCover = errors.New("coverage-instrumented builds are not modelled: their object must never be stored under the plain action ID")

func plainPath(id string) string {
	if i := strings.Index(id, " ["); i >= 0 {
		return id[:i]
	}
	return id
}

func (p *Package) depPaths() []string {
	out := make([]string, 0, len(p.Imports))
	for _, d := range p.Imports {
		if d != "C" {
			out = append(out, d)
		}
	}
	return out
}
