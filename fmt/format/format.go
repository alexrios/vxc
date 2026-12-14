// Package format runs the enabled formatters on one file: one parse and print when every formatter would leave it as
// it is, else each formatter in golangci-lint's order, exactly as its command does, skipping those that would not change it.
package format

import (
	"bytes"
	"context"
	"fmt"
	"go/ast"
	goformat "go/format"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	gciconfig "github.com/daixiang0/gci/pkg/config"
	"github.com/versatile-sh/vxc/fmt/internal/gcicore"
	"github.com/versatile-sh/vxc/fmt/internal/swaggo"
	gofumpt "mvdan.cc/gofumpt/format"

	"github.com/versatile-sh/vxc/fmt/gomod"
	"github.com/versatile-sh/vxc/fmt/internal/gofmt"
	"github.com/versatile-sh/vxc/fmt/internal/goimports"
	"github.com/versatile-sh/vxc/fmt/internal/lines"
)

// GoFmt configures the gofmt pass: -s and the -r rules.
type GoFmt struct {
	Simplify bool
	Rules    []gofmt.Rule
}

// GoFumpt configures gofumpt; an empty LangVersion or ModulePath is read from the file's go.mod, as gofumpt does.
// FixedPoint reruns gofumpt until its output is stable; otherwise its first pass is printed, as the gofumpt command does.
type GoFumpt struct {
	LangVersion string
	ModulePath  string
	IgnoreGoMod bool
	Extra       gofumpt.Extra
	FixedPoint  bool
}

// GoImports configures goimports: the comma-separated local prefixes of -local, and -format-only.
type GoImports struct {
	LocalPrefix string
	FormatOnly  bool
}

// Swaggo configures the swaggo stage; LocalPrefix is the goimports local-prefixes setting, which golangci-lint holds in a global that
// swaggo's imports pass reads whether or not goimports is enabled.
type Swaggo struct {
	LocalPrefix string
	InPlace     bool
}

// Pipeline is the enabled formatters (nil: disabled) and their settings. Exact runs each with no shortcut; TokenCheck tries a
// proof first; ListOnly skips the output of a changed file; Warn logs a failing formatter and keeps the text, as golangci-lint fmt.
type Pipeline struct {
	GoFmt      *GoFmt
	GoFumpt    *GoFumpt
	GoImports  *GoImports
	Swaggo     *Swaggo
	Gci        *gciconfig.Config
	Golines    *lines.Config
	Project    *gomod.Project
	Source     goimports.Source
	Exact      bool
	TokenCheck bool
	ListOnly   bool
	Warn       bool
}

// Result is the formatted output of one file with what it depended on, for the cache.
type Result struct {
	Out     []byte
	Changed bool
	Local   bool
	Fast    bool
	ModHash string

	Warnings []string
}

// ParseError is a file with no package clause under Warn, which golangci-lint fmt ends the run on.
type ParseError struct{ Err error }

// Error is the parser's message.
func (e *ParseError) Error() string { return e.Err.Error() }

// Unwrap returns the parser's error.
func (e *ParseError) Unwrap() error { return e.Err }

var rxGenerated = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`^// Code generated .* DO NOT EDIT\.$`) })

func isGenerated(f *ast.File) bool {
	for _, cg := range f.Comments {
		if cg.Pos() > f.Package {
			return false
		}
		for _, c := range cg.List {
			if rxGenerated().MatchString(c.Text) {
				return true
			}
		}
	}
	return false
}

// File formats src, the content of filename; explicit marks a file named on the command line or standard input, which
// gofumpt formats even when it is generated, and fragment accepts a program fragment as gofmt does on standard input.
func (p *Pipeline) File(ctx context.Context, filename string, src []byte, explicit, fragment bool) (Result, error) {
	return p.FileWith(ctx, nil, filename, src, explicit, fragment)
}

// FileWith is File with the token check on c, a worker's own Checker; a nil c checks with a fresh one.
func (p *Pipeline) FileWith(ctx context.Context, c *Checker, filename string, src []byte, explicit, fragment bool) (res Result, err error) {
	if p.Swaggo != nil && !p.Exact {
		exact := *p
		exact.Exact = true
		p = &exact
	}
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("%s: formatter panic: %v", filename, r)
		}
	}()
	if c != nil {
		c.memo = cleanMemo{}
	}
	gm := p.Project.ModFor(dirOf(filename))
	var fumptSeed []byte
	if gm != nil {
		res.ModHash = gm.Hash
	}
	if p.TokenCheck && !p.Exact && !fragment && p.singleStage() && len(p.GoFmt.Rules) == 0 && c.Clean(src, p.GoFmt.Simplify) {
		res.Out, res.Local, res.Fast = src, true, true
		return res, nil
	}
	if p.TokenCheck && !p.Exact && !fragment && p.fumptOnly() {
		switch c.Fumpt(src, p.fumptOptions(gm), explicit, p.GoFmt != nil && p.GoFmt.Simplify) {
		case VerdictClean:
			res.Out, res.Local, res.Fast = src, true, true
			return res, nil
		case VerdictDirty:
			if p.ListOnly {
				res.Changed, res.Local, res.Fast = true, true, true
				return res, nil
			}
		}
	}
	if c != nil {
		c.memo = cleanMemo{}
	}
	if p.TokenCheck && !p.Exact && !fragment && p.importsOnly() &&
		c.ImportsClean(src, p.GoFmt != nil && p.GoFmt.Simplify, p.GoImports.LocalPrefix, p.GoImports.FormatOnly) {
		res.Out, res.Local, res.Fast = src, true, true
		return res, nil
	}
	if p.TokenCheck && !p.Exact && !fragment && p.chained() {
		if out, ok := p.storeClean(c, src, gm, explicit); ok {
			res.Out, res.Changed = out, !bytes.Equal(out, src)
			res.Local, res.Fast = !res.Changed, !res.Changed
			return res, nil
		}
	}
	if p.TokenCheck && !p.Exact && !fragment && p.gciOnly() {
		if out, ok := c.GciFormat(src, p.Gci); ok {
			res.Out, res.Changed = out, !bytes.Equal(out, src)
			res.Local, res.Fast = !res.Changed, !res.Changed
			return res, nil
		}
	}
	if !p.Exact && !fragment && (p.GoFmt == nil || len(p.GoFmt.Rules) == 0) {
		ok, local, out, seed := p.fast(ctx, c, filename, src, explicit, gm)
		if ok {
			res.Out, res.Local, res.Fast = src, local, true
			return res, nil
		}
		if out != nil {
			res.Out, res.Changed = out, true
			return res, nil
		}
		fumptSeed = seed
	}
	if p.Warn && !fragment {
		if _, perr := parser.ParseFile(token.NewFileSet(), filename, src, parser.PackageClauseOnly); perr != nil {
			return res, &ParseError{Err: perr}
		}
	}
	out, err := p.chain(ctx, c, filename, src, explicit, fragment, gm, fumptSeed, &res.Warnings)
	if err != nil {
		return res, err
	}
	res.Out, res.Changed = out, !bytes.Equal(out, src)
	return res, nil
}

func (p *Pipeline) singleStage() bool {
	return p.GoImports == nil && p.Gci == nil && p.Golines == nil && p.GoFmt != nil && p.GoFumpt == nil
}

func (p *Pipeline) gciStore(c *Checker, data []byte) ([]byte, bool) {
	if !p.TokenCheck || p.Exact {
		return nil, false
	}
	return c.GciFormat(data, p.Gci)
}

func (p *Pipeline) importsOnly() bool {
	return p.GoImports != nil && p.GoFumpt == nil && p.Gci == nil && p.Golines == nil && (p.GoFmt == nil || len(p.GoFmt.Rules) == 0)
}

func (p *Pipeline) gciOnly() bool {
	return p.Gci != nil && p.GoFmt == nil && p.GoFumpt == nil && p.GoImports == nil && p.Golines == nil
}

func (p *Pipeline) fumptOnly() bool {
	return p.GoFumpt != nil && p.GoImports == nil && p.Gci == nil && p.Golines == nil && (p.GoFmt == nil || len(p.GoFmt.Rules) == 0)
}

func (p *Pipeline) fast(ctx context.Context, c *Checker, filename string, src []byte, explicit bool, gm *gomod.GoMod) (clean, local bool, out, seed []byte) {
	fset := token.NewFileSet()
	mode := parser.ParseComments
	if p.GoImports == nil {
		mode |= parser.SkipObjectResolution
	}
	f, perr := parser.ParseFile(fset, filename, src, mode)
	if perr != nil {
		return false, false, nil, nil
	}
	local = true
	tf := fset.File(f.FileStart)
	if p.Gci != nil {
		if raw, err := gciRaw(tf, f, src, p.Gci); err != nil || !bytes.Equal(raw, src) {
			return false, false, nil, nil
		}
	}
	if p.Golines != nil && !lines.Untouched(src, *p.Golines) {
		return false, false, nil, nil
	}
	if p.GoImports != nil && p.GoImports.FormatOnly {
		if !goimports.LayoutClean(fset, f, p.GoImports.LocalPrefix) {
			return false, false, nil, nil
		}
	} else if p.GoImports != nil {
		ok, self := goimports.Clean(ctx, fset, f, filename, p.GoImports.LocalPrefix, p.Source, p.Project.Env.GOROOT)
		if !ok {
			return false, false, nil, nil
		}
		local = self
	}
	ast.SortImports(fset, f)
	fumpt := p.GoFumpt != nil && (explicit || !isGenerated(f))
	if p.GoFmt != nil && p.GoFmt.Simplify {
		gofmt.Simplify(f)
	}
	var buf bytes.Buffer
	buf.Grow(len(src))
	if !fumpt || p.GoFmt != nil || p.GoImports != nil || p.Gci != nil || p.Golines != nil {
		if !p.proved(c, src) && !printsAs(&buf, fset, f, src) {
			return false, false, p.printed(&buf), nil
		}
	}
	if fumpt {
		gofumpt.File(fset, f, p.fumptOptions(gm))
		if !printsAs(&buf, fset, f, src) {
			seed := p.fumptSeed(&buf)
			if !p.GoFumpt.FixedPoint {
				return false, false, seed, nil
			}
			return false, false, nil, seed
		}
	}
	return true, local, nil, nil
}

func (p *Pipeline) proved(c *Checker, src []byte) bool {
	if !p.TokenCheck || p.singleStage() || p.fumptOnly() {
		return false
	}
	return c.cleanOf(src, p.GoFmt != nil && p.GoFmt.Simplify)
}

func (p *Pipeline) importsNative(c *Checker, src []byte, fragment bool) ([]byte, bool) {
	if !p.TokenCheck || p.Exact || fragment {
		return nil, false
	}
	return c.ImportsFormat(src, p.GoImports.LocalPrefix, p.GoImports.FormatOnly)
}

func (p *Pipeline) gofmtProved(c *Checker, src []byte, fragment bool) bool {
	if !p.TokenCheck || p.Exact || fragment || p.GoFumpt == nil || len(p.GoFmt.Rules) > 0 {
		return false
	}
	return c.cleanOf(src, p.GoFmt.Simplify)
}

func (p *Pipeline) nativeGofmt(c *Checker, src []byte, fragment bool) ([]byte, bool) {
	if fragment || len(p.GoFmt.Rules) > 0 {
		return nil, false
	}
	return c.Format(src, p.GoFmt.Simplify)
}

func (p *Pipeline) printed(buf *bytes.Buffer) []byte {
	if p.singleStage() {
		return buf.Bytes()
	}
	return nil
}

func (p *Pipeline) fumptSeed(buf *bytes.Buffer) []byte {
	if p.GoFmt == nil && p.GoImports == nil && p.Gci == nil && p.Golines == nil {
		return buf.Bytes()
	}
	return nil
}

func printsAs(buf *bytes.Buffer, fset *token.FileSet, f *ast.File, want []byte) bool {
	buf.Reset()
	return gofmt.Config.Fprint(buf, fset, f) == nil && bytes.Equal(buf.Bytes(), want)
}

func (p *Pipeline) fumptOptions(gm *gomod.GoMod) gofumpt.Options {
	o := gofumpt.Options{LangVersion: p.GoFumpt.LangVersion, ModulePath: p.GoFumpt.ModulePath, Extra: p.GoFumpt.Extra}
	if gm != nil && !p.GoFumpt.IgnoreGoMod {
		if o.LangVersion == "" {
			o.LangVersion = gm.Lang
		}
		if o.ModulePath == "" {
			o.ModulePath = gm.Path
		}
	}
	return o
}

const fumptPasses = 3

func (p *Pipeline) chain(ctx context.Context, c *Checker, filename string, src []byte, explicit, fragment bool, gm *gomod.GoMod, seed []byte, warns *[]string) ([]byte, error) {
	data := src
	if p.GoFmt != nil && !p.gofmtProved(c, data, fragment) {
		next, ok := p.nativeGofmt(c, data, fragment)
		if !ok {
			var err error
			next, err = gofmt.Source(filename, data, gofmt.Options{Simplify: p.GoFmt.Simplify, Rules: p.GoFmt.Rules}, fragment)
			if err = p.soften(warns, "gofmt", filename, data, err); err != nil {
				return nil, err
			}
		}
		if next != nil {
			data = next
		}
	}
	if p.GoFumpt != nil {
		opts := p.fumptOptions(gm)
		passes := 1
		if p.GoFumpt.FixedPoint {
			passes = fumptPasses
		}
		if seed != nil {
			data, passes = seed, fumptPasses-1
		}
		printedData := seed != nil
		for range passes {
			if printedData && p.TokenCheck && !p.Exact && !fragment && c.Fumpt(data, opts, explicit, false) == VerdictClean {
				break
			}
			printedData = true
			next, err := gofmt.Apply(filename, data, fragment, func(fset *token.FileSet, f *ast.File) {
				if explicit || !isGenerated(f) {
					gofumpt.File(fset, f, opts)
				}
			})
			if err = p.soften(warns, "gofumpt", filename, data, err); err != nil {
				return nil, err
			}
			if next == nil {
				break
			}
			stable := bytes.Equal(next, data)
			data = next
			if stable {
				break
			}
		}
	}
	printed := !p.Exact && (p.GoFmt != nil || p.GoFumpt != nil)
	var tree *parsed
	if p.GoImports != nil {
		if printed {
			tree = p.parseTree(c, filename, data)
		}
		if tree == nil || !p.importsClean(ctx, filename, tree) {
			if out, ok := p.importsNative(c, data, fragment); ok {
				data = out
			} else {
				opt := &goimports.Options{LocalPrefix: p.GoImports.LocalPrefix, FormatOnly: p.GoImports.FormatOnly, Fragment: true, Comments: true, TabIndent: true, TabWidth: 8}
				next, err := goimports.Process(ctx, filename, data, opt, p.Source, p.Project.Env.GOROOT)
				if err = p.soften(warns, "goimports", filename, data, err); err != nil {
					return nil, err
				}
				if next != nil {
					data = next
				}
			}
			tree, printed = nil, !p.Exact
		}
	}
	if p.Swaggo != nil {
		annotate := swaggo.Annotations
		if p.Swaggo.InPlace {
			annotate = swaggo.AnnotationsInPlace
		}
		next, err := annotate(filename, data)
		if err == nil {
			opt := &goimports.Options{LocalPrefix: p.Swaggo.LocalPrefix, Comments: true, TabIndent: true, TabWidth: 8}
			next, err = goimports.Process(ctx, filename, next, opt, p.Source, p.Project.Env.GOROOT)
		}
		if err = p.soften(warns, "swaggo", filename, data, err); err != nil {
			return nil, err
		}
		if next != nil {
			data = next
		}
		tree, printed = nil, !p.Exact
	}
	if p.Gci != nil {
		if printed && tree == nil {
			tree = p.parseTree(c, filename, data)
		}
		if tree == nil || !p.gciClean(tree, data) {
			if out, ok := p.gciStore(c, data); ok {
				data = out
			} else if _, next, err := gcicore.LoadFormat(data, filename, *p.Gci); err != nil {
				if err = p.soften(warns, "gci", filename, data, err); err != nil {
					return nil, err
				}
			} else if data = next; p.GoFmt == nil && p.GoFumpt == nil && p.GoImports == nil {
				if data, err = gofmt.Source(filename, data, gofmt.Options{}, fragment); err != nil {
					return nil, err
				}
			}
		}
	}
	if p.Golines != nil {
		next, err := lines.Process(data, *p.Golines)
		if err = p.soften(warns, "golines", filename, data, err); err != nil {
			return nil, err
		}
		if next != nil {
			data = next
		}
	}
	return data, nil
}

func (p *Pipeline) soften(warns *[]string, name, filename string, data []byte, err error) error {
	if err == nil || !p.Warn {
		return err
	}
	if _, perr := parser.ParseFile(token.NewFileSet(), filename, data, parser.PackageClauseOnly); perr != nil {
		return err
	}
	msg := err.Error()
	if name == "gofumpt" {
		msg = strings.TrimPrefix(msg, filename+":")
	}
	*warns = append(*warns, "("+name+") formatting file "+filename+": "+msg)
	return nil
}

type parsed struct {
	fset *token.FileSet
	f    *ast.File
}

func (p *Pipeline) parseTree(c *Checker, filename string, data []byte) *parsed {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, filename, data, parser.ParseComments)
	if err != nil {
		return nil
	}
	if p.TokenCheck && !p.Exact && c.cleanOf(data, false) {
		return &parsed{fset, f}
	}
	var buf bytes.Buffer
	if err := goformat.Node(&buf, fset, f); err != nil || !bytes.Equal(buf.Bytes(), data) {
		return nil
	}
	return &parsed{fset, f}
}

func (p *Pipeline) importsClean(ctx context.Context, filename string, t *parsed) bool {
	if p.GoImports.FormatOnly {
		return goimports.LayoutClean(t.fset, t.f, p.GoImports.LocalPrefix)
	}
	ok, _ := goimports.Clean(ctx, t.fset, t.f, filename, p.GoImports.LocalPrefix, p.Source, p.Project.Env.GOROOT)
	return ok
}

func (p *Pipeline) gciClean(t *parsed, data []byte) bool {
	raw, err := gciRaw(t.fset.File(t.f.FileStart), t.f, data, p.Gci)
	return err == nil && bytes.Equal(raw, data)
}

func dirOf(filename string) string {
	abs, err := filepath.Abs(filename)
	if err != nil {
		return filepath.Dir(filename)
	}
	return filepath.Dir(abs)
}
