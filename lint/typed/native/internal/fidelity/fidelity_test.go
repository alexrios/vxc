package fidelity_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/scanner"
	"go/token"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/mod/sumdb/dirhash"
	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typed/native/appends"
	_ "github.com/versatile-sh/vxc/lint/typed/native/asmdecl"
	"github.com/versatile-sh/vxc/lint/typed/native/assign"
	"github.com/versatile-sh/vxc/lint/typed/native/atomic"
	_ "github.com/versatile-sh/vxc/lint/typed/native/atomicalign"
	_ "github.com/versatile-sh/vxc/lint/typed/native/bools"
	_ "github.com/versatile-sh/vxc/lint/typed/native/buildtag"
	_ "github.com/versatile-sh/vxc/lint/typed/native/cgocall"
	_ "github.com/versatile-sh/vxc/lint/typed/native/composite"
	_ "github.com/versatile-sh/vxc/lint/typed/native/deepequalerrors"
	"github.com/versatile-sh/vxc/lint/typed/native/defers"
	_ "github.com/versatile-sh/vxc/lint/typed/native/directive"
	_ "github.com/versatile-sh/vxc/lint/typed/native/errorsas"
	_ "github.com/versatile-sh/vxc/lint/typed/native/fieldalignment"
	_ "github.com/versatile-sh/vxc/lint/typed/native/framepointer"
	_ "github.com/versatile-sh/vxc/lint/typed/native/hostport"
	_ "github.com/versatile-sh/vxc/lint/typed/native/httpmux"
	_ "github.com/versatile-sh/vxc/lint/typed/native/httpresponse"
	"github.com/versatile-sh/vxc/lint/typed/native/ifaceassert"
	"github.com/versatile-sh/vxc/lint/typed/native/inline"
	"github.com/versatile-sh/vxc/lint/typed/native/internal/xtools/analysis/analyzerutil"
	"github.com/versatile-sh/vxc/lint/typed/native/loopclosure"
	"github.com/versatile-sh/vxc/lint/typed/native/nilfunc"
	"github.com/versatile-sh/vxc/lint/typed/native/printf"
	"github.com/versatile-sh/vxc/lint/typed/native/reflectvaluecompare"
	"github.com/versatile-sh/vxc/lint/typed/native/shadow"
	_ "github.com/versatile-sh/vxc/lint/typed/native/shift"
	"github.com/versatile-sh/vxc/lint/typed/native/sigchanyzer"
	"github.com/versatile-sh/vxc/lint/typed/native/slog"
	_ "github.com/versatile-sh/vxc/lint/typed/native/sortslice"
	"github.com/versatile-sh/vxc/lint/typed/native/stdmethods"
	_ "github.com/versatile-sh/vxc/lint/typed/native/stdversion"
	"github.com/versatile-sh/vxc/lint/typed/native/stringintconv"
	_ "github.com/versatile-sh/vxc/lint/typed/native/structtag"
	"github.com/versatile-sh/vxc/lint/typed/native/testinggoroutine"
	"github.com/versatile-sh/vxc/lint/typed/native/tests"
	"github.com/versatile-sh/vxc/lint/typed/native/timeformat"
	"github.com/versatile-sh/vxc/lint/typed/native/unmarshal"
	"github.com/versatile-sh/vxc/lint/typed/native/unreachable"
	"github.com/versatile-sh/vxc/lint/typed/native/unsafeptr"
	"github.com/versatile-sh/vxc/lint/typed/native/unusedresult"
	"github.com/versatile-sh/vxc/lint/typed/native/unusedwrite"
	"github.com/versatile-sh/vxc/lint/typed/native/waitgroup"
)

const (
	xtoolsVersion       = "v0.52.0"
	xtoolsHash          = "h1:ryxg4U63oaUYk7uOLTF37n43f4qgtGvqV4Ioit1BaEs="
	analysisutilVersion = "v0.7.1"
	commentVersion      = "v1.5.0"
	analysisutilHash    = "h1:ZMCjoue3DtDWQ5WyU16YbjbQEQ3VuzwxALrpYd+HeKk="
	commentHash         = "h1:X82FLl+TswsUMpMh17srGRuKaaXprTaytmEpgnKIDu8="
	vxcNative           = "github.com/versatile-sh/vxc/lint/typed/native/internal/"
)

type tree struct {
	name     string
	dropped  []string
	upstream string
	copy     string
	skipped  []string
	modified map[string]map[string]string
	data     []string
	rewrite  [][2]string
}

func xtoolsTree(t *testing.T, root, dir string) tree {
	t.Helper()
	return tree{
		name:     "x/tools internal/" + dir,
		upstream: filepath.Join(root, "internal", dir),
		copy:     filepath.Join("..", "xtools", dir),
		rewrite:  [][2]string{{"golang.org/x/tools/internal/", vxcNative + "xtools/"}},
	}
}

func verifyHash(t *testing.T, dir, module, version, want string) {
	t.Helper()
	got, err := dirhash.HashDir(dir, module+"@"+version, dirhash.Hash1)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("%s@%s: source hash %s, expected %s", module, version, got, want)
	}
}

func modCacheDir(t *testing.T, module, version string) string {
	t.Helper()
	out, err := exec.Command("go", "env", "GOMODCACHE").Output()
	if err != nil {
		t.Fatalf("go env: %v", err)
	}
	dir := filepath.Join(strings.TrimSpace(string(out)), filepath.FromSlash(module)+"@"+version)
	if _, err := os.Stat(dir); err == nil {
		return dir
	}
	cmd := exec.Command("go", "mod", "download", module+"@"+version)
	cmd.Dir = t.TempDir()
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=-mod=mod")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("download %s@%s: %v\n%s", module, version, err, out)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestXtoolsFidelity(t *testing.T) {
	root := modCacheDir(t, "golang.org/x/tools", xtoolsVersion)
	verifyHash(t, root, "golang.org/x/tools", xtoolsVersion, xtoolsHash)
	trees := []tree{}
	for _, d := range []string{
		"analysis/analyzerutil", "analysis/intconv", "analysis/typeindex", "astutil", "astutil/free", "cursorutil", "fmtstr", "moreiters", "moremaps",
		"packagepath", "refactor", "refactor/inline", "stdlib", "typeparams", "typesinternal", "typesinternal/typeindex", "versions", "testfiles",
	} {
		tr := xtoolsTree(t, root, d)
		switch d {
		case "stdlib":
			tr.data = []string{"testdata"}
			tr.modified = map[string]map[string]string{"manifest.go": {"imports": "d88ae06a0d48c87a", "var PackageSymbols": "f3831cb04cbe9e79"}, "stdlib.go": {"HasPackage": "264b721b7f7c044d"}}
		case "typesinternal":
			tr.skipped = []string{"errorcode_test.go"}
			tr.modified = map[string]map[string]string{"toonew.go": {"TooNewStdSymbols": "4f02702b08dbbeaf"}}
		case "versions":
			tr.modified = map[string]map[string]string{"types_test.go": {"TestToolchain122": ""}}
		case "refactor":
			tr.skipped = []string{"delete_test.go"}
		case "refactor/inline":
			tr.skipped = []string{"everything_test.go", "falcon_test.go", "inline_test.go"}
			tr.data = []string{"testdata"}
		case "testfiles":
			tr.skipped = []string{"testfiles_test.go"}
		}
		trees = append(trees, tr)
	}
	compareAll(t, trees)
	compareTree(t, tree{
		name:     "gofixdirective",
		upstream: filepath.Join(root, "go", "analysis", "passes", "internal", "gofixdirective"),
		copy:     filepath.Join("..", "xtools", "gofixdirective"),
		rewrite:  [][2]string{{"golang.org/x/tools/internal/", vxcNative + "xtools/"}},
	})
	for _, f := range []string{"LICENSE", "PATENTS"} {
		sameBytes(t, filepath.Join(root, f), filepath.Join("..", "xtools", f))
	}
	if got := goFiles(t, filepath.Join("..", "xtools", "testenv")); !slices.Equal(got, []string{"testenv.go", "testenv_test.go"}) {
		t.Fatalf("testenv must hold only the vxc-owned files: %v", got)
	}
}

var govetPasses = []string{
	"appends", "asmdecl", "assign", "atomic", "atomicalign", "bools", "buildtag", "cgocall", "composite", "deepequalerrors",
	"defers", "directive", "errorsas", "fieldalignment", "findcall", "framepointer", "hostport", "httpmux", "httpresponse", "ifaceassert",
	"inline", "loopclosure", "nilfunc", "printf", "reflectvaluecompare", "shadow", "shift", "sigchanyzer", "slog", "sortslice", "stdmethods",
	"stdversion", "stringintconv", "structtag", "testinggoroutine", "tests", "timeformat", "unmarshal", "unreachable", "unsafeptr",
	"unusedresult", "unusedwrite", "waitgroup",
}

var govetModified = map[string]map[string]map[string]string{
	"cgocall":  {"cgocall_test.go": {"Test": "3061c4a46771630d"}},
	"findcall": {"findcall.go": {"imports": "f3b99687c3f8ad75", "run": "1d65dd4cf4f2ae1d", "var Analyzer": "c4e04dce2929d146"}},
	"asmdecl": {"asmdecl.go": {
		"imports": "dd8830bb7a771cdd", "init": "", "run": "fc739a22911aba41",
		"var asmPlusBuild,asmTEXT,asmDATA,asmNamedFP,asmUnnamedFP,asmSP,asmOpcode,ppc64Suff,abiSuff":    "6acf1f07274b13b9",
		"var re,asmPlusBuild,asmTEXT,asmDATA,asmNamedFP,asmUnnamedFP,asmSP,asmOpcode,ppc64Suff,abiSuff": "",
		"var setup": "fcdfbe7d0c838321",
	}},
	"framepointer": {"framepointer.go": {"imports": "8cdff50c979285af", "run": "91800da7d91f2a02", "var arches": "c640cc6099f2cc8b"}, "framepointer_test.go": {"Test": "e317c358b7863e6a", "imports": "8b909b65601cf284"}},
}

var literalDoc = map[string]struct {
	analyzer *analysis.Analyzer
	modified map[string]string
	file     string
}{
	"appends":             {analyzer: appends.Analyzer, modified: map[string]string{"const docText": "907078a65b321810", "imports": "972ff48ab168ca33", "var Analyzer": "d80ce52433157277", "var doc": ""}},
	"assign":              {analyzer: assign.Analyzer, modified: map[string]string{"const docText": "9ab04176e0ad6b19", "imports": "15a03cb6229ed12a", "var Analyzer": "0b10f0b896f490e1", "var doc": ""}},
	"atomic":              {analyzer: atomic.Analyzer, modified: map[string]string{"const docText": "d68589bd8ffd67fa", "imports": "6d334b85079f0663", "var Analyzer": "7e3db87b8966a7ce", "var doc": ""}},
	"defers":              {analyzer: defers.Analyzer, modified: map[string]string{"const docText": "a09054e860a74742", "imports": "a84f93adfa1776dd", "var Analyzer": "6819e25f40029cf8", "var doc": ""}},
	"ifaceassert":         {analyzer: ifaceassert.Analyzer, modified: map[string]string{"const docText": "b4fe7c5bee25ae92", "imports": "4192aaceaa5e0b47", "var Analyzer": "3712c0632005cff9", "var doc": ""}},
	"nilfunc":             {analyzer: nilfunc.Analyzer, modified: map[string]string{"const docText": "f5460baa3f3e33fc", "imports": "05955d17c2a2b22f", "var Analyzer": "5339f7aa1f68acde", "var doc": ""}},
	"inline":              {analyzer: inline.Analyzer, modified: map[string]string{"const docText": "3f850126778f43d8", "imports": "b12f27b6d805c588", "var Analyzer": "0e28f9a054f208da", "var doc": ""}},
	"unusedwrite":         {analyzer: unusedwrite.Analyzer, modified: map[string]string{"const docText": "d056df0f17f690d3", "imports": "5483fce6cb2fb164", "var Analyzer": "2d1105636753c7d1", "var doc": ""}},
	"printf":              {analyzer: printf.Analyzer, modified: map[string]string{"checkPrint": "f9db0083ba6ddc91", "const docText": "209a01a9330b096a", "imports": "7a74ac8c51469a78", "var Analyzer": "8b3ee1df348b25a4", "var doc": "", "var printFormatRE": "100531d565e28c52"}},
	"unsafeptr":           {analyzer: unsafeptr.Analyzer, modified: map[string]string{"const docText": "e713aa0b5ebc2362", "imports": "05955d17c2a2b22f", "var Analyzer": "f1e15d0371e4e396", "var doc": ""}},
	"reflectvaluecompare": {analyzer: reflectvaluecompare.Analyzer, modified: map[string]string{"const docText": "e575c116d7e27604", "imports": "0186de06560d66c7", "var Analyzer": "8202eb91a02961da", "var doc": ""}},
	"sigchanyzer":         {analyzer: sigchanyzer.Analyzer, modified: map[string]string{"const docText": "7c0d3730440f4b72", "imports": "fac1daad05327b88", "var Analyzer": "b9290b1bd2d921aa", "var doc": ""}},
	"slog":                {analyzer: slog.Analyzer, modified: map[string]string{"const docText": "fea507f0d7d560ef", "imports": "415b947af6624196", "var Analyzer": "aac5bebc95a214e5", "var doc": ""}},
	"stdmethods":          {analyzer: stdmethods.Analyzer, modified: map[string]string{"const docText": "f9f36abd02659a2d", "imports": "c6ab8de1ccd001f1", "var Analyzer": "8ffb8144d70b17ca", "var doc": ""}},
	"stringintconv":       {analyzer: stringintconv.Analyzer, modified: map[string]string{"const docText": "c3cae3e3bb2c8b15", "imports": "71adeff1e7496441", "var Analyzer": "1a4f32b8957ba0f5", "var doc": ""}, file: "string.go"},
	"testinggoroutine":    {analyzer: testinggoroutine.Analyzer, modified: map[string]string{"const docText": "bfb9933b3388db5c", "imports": "5d3565840e40edee", "var Analyzer": "c6addfb75cf20315", "var doc": ""}},
	"timeformat":          {analyzer: timeformat.Analyzer, modified: map[string]string{"const docText": "58e69c30625566f3", "imports": "151253e8048ba2f8", "var Analyzer": "98c73bf0460252f1", "var doc": ""}},
	"unmarshal":           {analyzer: unmarshal.Analyzer, modified: map[string]string{"const docText": "3ba75e69b9c4715b", "imports": "fe3c033b4532ed2c", "var Analyzer": "afde0be2bc6eb6da", "var doc": ""}},
	"loopclosure":         {analyzer: loopclosure.Analyzer, modified: map[string]string{"const docText": "dc15b32653864087", "imports": "bc28e73c3eeebfe1", "var Analyzer": "a61f961cd4c4272a", "var doc": ""}},
	"shadow":              {analyzer: shadow.Analyzer, modified: map[string]string{"const docText": "8b0555eecf2c7dc2", "imports": "595c1f2703b57436", "var Analyzer": "f84bdf7bf57f8e24", "var doc": ""}},
	"tests":               {analyzer: tests.Analyzer, modified: map[string]string{"const docText": "0b447ff6adc5b0ba", "imports": "a8614376598935c9", "var Analyzer": "5a5390b2574197aa", "var doc": ""}},
	"unreachable":         {analyzer: unreachable.Analyzer, modified: map[string]string{"const docText": "7d0065cfa3486f60", "imports": "8ba4d9d278d75efe", "var Analyzer": "51baae8d68bac523", "var doc": ""}},
	"unusedresult":        {analyzer: unusedresult.Analyzer, modified: map[string]string{"const docText": "089531358032b7cc", "imports": "ccae39de5d5517af", "var Analyzer": "50c03614b2152d63", "var doc": ""}},
	"waitgroup":           {analyzer: waitgroup.Analyzer, modified: map[string]string{"const docText": "4aefb6772a0fce39", "imports": "fd8eb04138eab7b9", "var Analyzer": "bb00086919047d7b", "var doc": ""}},
}

func TestGovetPassesFidelity(t *testing.T) {
	root := modCacheDir(t, "golang.org/x/tools", xtoolsVersion)
	verifyHash(t, root, "golang.org/x/tools", xtoolsVersion, xtoolsHash)
	for _, name := range govetPasses {
		t.Run(name, func(t *testing.T) {
			upstream := filepath.Join(root, "go", "analysis", "passes", name)
			tr := tree{
				name:     "x/tools go/analysis/passes/" + name,
				upstream: upstream,
				copy:     filepath.Join("..", "..", name),
				data:     []string{"testdata"},
				modified: govetModified[name],
				rewrite: [][2]string{
					{"golang.org/x/tools/internal/", vxcNative + "xtools/"},
					{"golang.org/x/tools/go/analysis/passes/" + name, strings.TrimSuffix(vxcNative, "internal/") + name},
				},
			}
			lit, literal := literalDoc[name]
			if literal {
				file := name + ".go"
				if lit.file != "" {
					file = lit.file
				}
				tr.modified = map[string]map[string]string{file: lit.modified}
				tr.dropped = []string{"//go:embed doc.go"}
			}
			compareTree(t, tr)
			sameBytes(t, filepath.Join(root, "LICENSE"), filepath.Join("..", "..", name, "LICENSE"))
			docUpstream, err := os.ReadFile(filepath.Join(upstream, "doc.go"))
			if err != nil {
				return
			}
			docCopy, err := os.ReadFile(filepath.Join(tr.copy, "doc.go"))
			if err != nil {
				t.Fatal(err)
			}
			header, body, _ := bytes.Cut(docCopy, []byte("\n\n"))
			if !strings.HasPrefix(string(header), "// Code generated from golang.org/x/tools@"+xtoolsVersion+"/go/analysis/passes/"+name+"/doc.go;") || !bytes.Equal(body, docUpstream) {
				t.Errorf("doc.go is the analyzer's embedded documentation and must equal upstream after its generated header")
			}
			if literal && lit.analyzer.Doc != analyzerutil.MustExtractDoc(string(docUpstream), name) {
				t.Errorf("the literal Doc of the port must be what upstream extracts from doc.go at init")
			}
		})
	}
}

func TestAnalysisutilFidelity(t *testing.T) {
	au := modCacheDir(t, "github.com/gostaticanalysis/analysisutil", analysisutilVersion)
	cm := modCacheDir(t, "github.com/gostaticanalysis/comment", commentVersion)
	verifyHash(t, au, "github.com/gostaticanalysis/analysisutil", analysisutilVersion, analysisutilHash)
	verifyHash(t, cm, "github.com/gostaticanalysis/comment", commentVersion, commentHash)
	rewrite := [][2]string{
		{"github.com/gostaticanalysis/comment/passes/commentmap", vxcNative + "analysisutil/comment/commentmap"},
		{"github.com/gostaticanalysis/comment", vxcNative + "analysisutil/comment"},
		{"github.com/gostaticanalysis/analysisutil", vxcNative + "analysisutil"},
	}
	modified := map[string]map[string]string{
		"call_test.go":       {"var callAnalyzer": "03ee29f036b7d762"},
		"diagnostic_test.go": {"TestReportWithoutIgnore": "6f78a8188bfaa3ac"},
		"file_test.go":       {"TestIsGeneratedFile": "220910192172b1f3"},
		"ssa_test.go":        {"TestUsed": "4658a13c2acf86a7"},
		"ssainspect_test.go": {"var ssainspectAnalyzer": "e916fe094cb3d89a"},
		"types_test.go":      {"TestField": "1e1536cd2b932cef", "TestObjectOf": "a2bcfa34fc3ca138", "TestUnder": "4657c67b8279bf7c"},
	}
	trees := []tree{
		{name: "analysisutil", upstream: au, copy: filepath.Join("..", "analysisutil"), skipped: []string{"pkg_test.go", "go.mod", "go.sum", "README.md"}, data: []string{"testdata"}, modified: modified, rewrite: rewrite},
		{name: "comment", upstream: cm, copy: filepath.Join("..", "analysisutil", "comment"), skipped: []string{"go.mod", "go.sum", "README.md", "CHANGELOG.md", "version.txt"}, data: []string{"testdata"}, modified: map[string]map[string]string{"comment_test.go": {"TestMaps_CommentsByPosLine": "eea03516495c164e"}}, rewrite: rewrite},
		{name: "commentmap", upstream: filepath.Join(cm, "passes", "commentmap"), copy: filepath.Join("..", "analysisutil", "comment", "commentmap"), data: []string{"testdata"}, modified: map[string]map[string]string{"commentmap_test.go": {"Test_Maps_Ignore": "81968f0fc01e9816", "imports": "4134968c50dd6ce4", "parseTestdata": "da3a7067478378a2"}}, rewrite: rewrite},
	}
	compareAll(t, trees)
	sameBytes(t, filepath.Join(au, "LICENSE"), filepath.Join("..", "analysisutil", "LICENSE"))
	sameBytes(t, filepath.Join(cm, "LICENSE"), filepath.Join("..", "analysisutil", "LICENSE-comment"))
}

func compareAll(t *testing.T, trees []tree) {
	t.Helper()
	for _, tr := range trees {
		t.Run(tr.name, func(t *testing.T) { compareTree(t, tr) })
	}
}

func goFiles(t *testing.T, dir string) []string {
	t.Helper()
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range ents {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".go") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	return names
}

func compareTree(t *testing.T, tr tree) {
	t.Helper()
	up := goFiles(t, tr.upstream)
	cp := goFiles(t, tr.copy)
	var want []string
	for _, f := range up {
		if !slices.Contains(tr.skipped, f) {
			want = append(want, f)
		}
	}
	if !slices.Equal(want, cp) {
		t.Fatalf("files differ: upstream minus skipped %v, copy %v", want, cp)
	}
	for _, f := range cp {
		got, gotDirectives := normalize(t, filepath.Join(tr.copy, f), nil)
		exp, expDirectives := normalize(t, filepath.Join(tr.upstream, f), tr.rewrite)
		expDirectives = slices.DeleteFunc(expDirectives, func(d string) bool { return slices.Contains(tr.dropped, d) })
		if !slices.Equal(gotDirectives, expDirectives) {
			t.Errorf("%s: directives differ: %v vs %v", f, gotDirectives, expDirectives)
		}
		if hasCopyright(t, filepath.Join(tr.upstream, f)) != hasCopyright(t, filepath.Join(tr.copy, f)) {
			t.Errorf("%s: the copyright header differs from upstream", f)
		}
		diff := diffDecls(got, exp)
		pinned, isModified := tr.modified[f]
		hashes := map[string]string{}
		for _, k := range diff {
			hashes[strings.TrimSuffix(k, "#1")] = hashOf(got, k)
		}
		if !isModified {
			if len(diff) > 0 {
				t.Errorf("%s: declarations differ from upstream: %v", f, diff)
			}
			continue
		}
		if !maps.Equal(pinned, hashes) {
			t.Errorf("%s: modified declarations %v, pinned %v", f, hashes, pinned)
		}
	}
	for _, d := range tr.data {
		sameDir(t, filepath.Join(tr.upstream, d), filepath.Join(tr.copy, d))
	}
}

func sameBytes(t *testing.T, a, b string) {
	t.Helper()
	x, err := os.ReadFile(a)
	if err != nil {
		t.Fatal(err)
	}
	y, err := os.ReadFile(b)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(x, y) {
		t.Errorf("%s differs from %s", b, a)
	}
}

func sameDir(t *testing.T, a, b string) {
	t.Helper()
	count := 0
	err := filepath.WalkDir(a, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(a, p)
		sameBytes(t, p, filepath.Join(b, rel))
		count++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	copied := 0
	_ = filepath.WalkDir(b, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			copied++
		}
		return nil
	})
	if copied != count {
		t.Errorf("%s holds %d files, upstream %d", b, copied, count)
	}
}

func normalize(t *testing.T, path string, rewrite [][2]string) (map[string]string, []string) {
	t.Helper()
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	var directives []string
	for _, cg := range f.Comments {
		for _, c := range cg.List {
			if strings.HasPrefix(c.Text, "//go:") || strings.HasPrefix(c.Text, "//line ") {
				directives = append(directives, c.Text)
			}
		}
	}
	out := map[string]string{"package": f.Name.Name}
	var imports []string
	seen := map[string]int{}
	for _, d := range f.Decls {
		if gd, ok := d.(*ast.GenDecl); ok && gd.Tok == token.IMPORT {
			for _, s := range gd.Specs {
				im := s.(*ast.ImportSpec)
				p, _ := strconv.Unquote(im.Path.Value)
				for _, r := range rewrite {
					if strings.HasPrefix(p, r[0]) {
						p = r[1] + strings.TrimPrefix(p, r[0])
						break
					}
				}
				name := ""
				if im.Name != nil {
					name = im.Name.Name
				}
				imports = append(imports, name+" "+p)
			}
			continue
		}
		out[declKey(d, seen)] = tokens(fset, src, d)
	}
	sort.Strings(imports)
	out["imports"] = strings.Join(imports, "\n")
	return out, directives
}

func tokens(fset *token.FileSet, src []byte, d ast.Decl) string {
	start := fset.Position(d.Pos()).Offset
	end := fset.Position(d.End()).Offset
	text := src[start:end]
	var sc scanner.Scanner
	file := token.NewFileSet().AddFile("", -1, len(text))
	sc.Init(file, text, nil, 0)
	var b strings.Builder
	for {
		_, tok, lit := sc.Scan()
		if tok == token.EOF {
			break
		}
		b.WriteString(tok.String())
		b.WriteByte(' ')
		b.WriteString(lit)
		b.WriteByte('\n')
	}
	return b.String()
}

func declKey(d ast.Decl, seen map[string]int) string {
	base := declName(d)
	seen[base]++
	return base + "#" + strconv.Itoa(seen[base])
}

func declName(d ast.Decl) string {
	switch d := d.(type) {
	case *ast.FuncDecl:
		if d.Recv != nil && len(d.Recv.List) > 0 {
			var buf bytes.Buffer
			_ = printer.Fprint(&buf, token.NewFileSet(), d.Recv.List[0].Type)
			return "(" + buf.String() + ")." + d.Name.Name
		}
		return d.Name.Name
	case *ast.GenDecl:
		var names []string
		for _, s := range d.Specs {
			switch s := s.(type) {
			case *ast.TypeSpec:
				names = append(names, s.Name.Name)
			case *ast.ValueSpec:
				for _, n := range s.Names {
					names = append(names, n.Name)
				}
			case *ast.ImportSpec:
				names = append(names, "import")
			}
		}
		return d.Tok.String() + " " + strings.Join(names, ",")
	}
	return "decl"
}

func diffDecls(got, want map[string]string) []string {
	var diff []string
	for k, v := range want {
		if g, ok := got[k]; !ok || g != v {
			diff = append(diff, k)
		}
	}
	for k := range got {
		if _, ok := want[k]; !ok {
			diff = append(diff, k)
		}
	}
	sort.Strings(diff)
	return slices.Compact(diff)
}

func hashOf(decls map[string]string, key string) string {
	text, ok := decls[key]
	if !ok {
		return ""
	}
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:8])
}

func hasCopyright(t *testing.T, path string) bool {
	t.Helper()
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	head, _, _ := bytes.Cut(src, []byte("\npackage "))
	return bytes.Contains(head, []byte("Copyright"))
}

func TestGovetPortsOmitInternalComments(t *testing.T) {
	for _, name := range []string{"printf", "unsafeptr", "findcall", "inline", "unusedwrite"} {
		dir := filepath.Join("..", "..", name)
		for _, file := range goFiles(t, dir) {
			path := filepath.Join(dir, file)
			fset := token.NewFileSet()
			f, err := parser.ParseFile(fset, path, nil, parser.ParseComments|parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}
			if !ast.IsGenerated(f) || !hasCopyright(t, path) {
				t.Errorf("%s: missing provenance or copyright", path)
			}
			for _, group := range f.Comments {
				if group.Pos() > f.Package && group.Text() != "" {
					t.Errorf("%s: internal comment", fset.Position(group.Pos()))
					break
				}
			}
		}
	}
}
