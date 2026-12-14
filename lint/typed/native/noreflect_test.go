package native_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func reflectImporters(t *testing.T) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == "testdata" {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		f, perr := parser.ParseFile(token.NewFileSet(), p, nil, parser.ImportsOnly)
		if perr != nil {
			return perr
		}
		for _, imp := range f.Imports {
			if imp.Path.Value == `"reflect"` {
				out = append(out, filepath.ToSlash(p))
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(out)
	return out
}

func TestNativeRulesImportReflectOnlyWhereTheyAlreadyDid(t *testing.T) {
	want := []string{
		"assign/assign.go",
		"config/config.go",
		"deprecated/deprecated.go",
		"errcheck/errcheck.go",
		"errchkjson/safety.go",
		"exhaustive/enumerated.go",
		"exhaustive/finder.go",
		"exhaustruct/fields.go",
		"facts/nilness/nilness.go",
		"facts/purity/purity.go",
		"forcetypeassert/forcetypeassert.go",
		"godoclint/inspect/inspector.go",
		"gomoddirectives/gomoddirectives.go",
		"gomodguard/gomodguard.go",
		"gomodguardv2/gomodguardv2.go",
		"gosec/internal/core/rule.go",
		"gosec/internal/rules/secret_serialization.go",
		"internal/analysisutil/comment/commentmap/commentmap.go",
		"internal/callcheck/callcheck.go",
		"internal/check/equal.go",
		"internal/check/same.go",
		"internal/xtools/analysis/typeindex/typeindex.go",
		"internal/xtools/astutil/clone.go",
		"internal/xtools/astutil/equal.go",
		"internal/xtools/refactor/inline/inline.go",
		"internal/xtools/refactor/inline/util.go",
		"internal/xtools/typeparams/copytermlist.go",
		"internal/xtools/typesinternal/types.go",
		"ir/buildir/buildir.go",
		"ir/func.go",
		"ir/print.go",
		"ir/ssa.go",
		"misspell/misspell.go",
		"modernize/internal/xtools/analysis/typeindex/typeindex.go",
		"modernize/internal/xtools/astutil/clone.go",
		"modernize/internal/xtools/astutil/equal.go",
		"modernize/internal/xtools/typesinternal/types.go",
		"modernize/linter.go",
		"modernize/omitzero.go",
		"printf/printf.go",
		"protogetter/processor.go",
		"s1017/s1017.go",
		"sa4000/sa4000.go",
		"sa4018/sa4018.go",
		"sa5008/xml.go",
		"sa5012/sa5012.go",
		"structtag/structtag.go",
		"tagalign/tagalign.go",
		"unparam/functions.go",
		"unused/unify.go",
		"waitgroup/waitgroup.go",
	}
	got := reflectImporters(t)
	for _, p := range got {
		if !slices.Contains(want, p) {
			t.Errorf("%s imports reflect: native rules run on the hot path of every package, so read types through go/types instead", p)
		}
	}
	for _, p := range want {
		if !slices.Contains(got, p) {
			t.Errorf("%s no longer imports reflect: remove it from the allowlist", p)
		}
	}
}
