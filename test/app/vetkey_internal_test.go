package app

import (
	"testing"

	"github.com/versatile-sh/vxc/kit/cache"
	"github.com/versatile-sh/vxc/kit/load"
	"github.com/versatile-sh/vxc/test/resultcache"
)

func TestOnlyTheKeysOfVerdictsNameTheVetEngine(t *testing.T) {
	x := &load.Package{ImportPath: "example.com/x", Name: "x", Dir: t.TempDir()}
	main := &load.Package{ImportPath: "example.com/x.test", Name: "main", GoFiles: []string{"_testmain.go"}, ForTest: "example.com/x", Dir: x.Dir, Imported: []*load.Package{x}}
	seen := map[string]string{}
	var record string
	none := cache.Key{}.String()
	for _, o := range []options{
		{build: "go"}, {build: "native"}, {build: "scheduled"},
		{build: "go", vxlintExe: "/a/vxlint", vxlintID: "one"}, {build: "go", vxlintExe: "/a/vxlint", vxlintID: "two"},
		{build: "scheduled", vxlintExe: "/a/vxlint", vxlintID: "one"},
	} {
		ld := loaded{res: &load.Result{Packages: []*load.Package{x, main}}, env: map[string]string{}, hashes: resultcache.NewFileHashes(), dir: x.Dir, vet: o.vetIdentity()}
		results, binaries := resultKeys(goFlags{}, ld, []*load.Package{x})
		for kind, k := range map[string]string{"result": results[x.ImportPath].String(), "binary": binaries[x.ImportPath].String()} {
			if at, dup := seen[k]; dup || k == none {
				t.Errorf("%s key under %q is the one of %s", kind, ld.vet, at)
			}
			seen[k] = kind + " under " + ld.vet
		}
		r := recordKeys(goFlags{}, ld, []*load.Package{x})[x.ImportPath].String()
		if record != "" && r != record {
			t.Errorf("the key of what a test reads changed with the vet engine %q: the selection would forget it", ld.vet)
		}
		record = r
	}
}

func TestTheScheduledBuildHasOneNameInTheKeys(t *testing.T) {
	for _, id := range []string{"", "one"} {
		old, renamed := options{build: "scheduled", vxlintExe: id, vxlintID: id}.vetIdentity(), options{build: "native:deps", vxlintExe: id, vxlintID: id}.vetIdentity()
		if old != renamed || old == (options{build: "native", vxlintExe: id, vxlintID: id}).vetIdentity() {
			t.Errorf("scheduled is %q, native:deps is %q", old, renamed)
		}
	}
}
