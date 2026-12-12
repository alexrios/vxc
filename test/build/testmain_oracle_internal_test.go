package build

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

type oracleCase struct {
	name  string
	files map[string]string
	pkg   Package
	in    Instrument
	cgo   bool
}

func oracleCases() []oracleCase {
	plain := map[string]string{
		"p/p.go":      "package p\n\nfunc Add(a, b int) int { return a + b }\n",
		"p/p_test.go": "package p\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc TestMain(m *testing.M) { os.Exit(m.Run()) }\n\nfunc TestAdd(t *testing.T) {\n\tif Add(1, 2) != 3 {\n\t\tt.Fatal(\"add\")\n\t}\n}\n\nfunc ExampleAdd() {}\n",
		"p/x_test.go": "package p_test\n\nimport (\n\t\"testing\"\n\n\t\"example.com/m/p\"\n)\n\nfunc TestExternal(t *testing.T) { _ = p.Add(1, 1) }\n",
	}
	tagged := map[string]string{
		"p/p.go":      "package p\n",
		"p/t.go":      "//go:build vxtag\n\npackage p\n\nconst Tagged = true\n",
		"p/p_test.go": "package p\n\nimport \"testing\"\n\nfunc TestTagged(t *testing.T) { _ = Tagged }\n",
	}
	cgo := map[string]string{
		"p/p.go":      "package p\n\n// int one(void) { return 1; }\nimport \"C\"\n\nfunc One() int { return int(C.one()) }\n",
		"p/p_test.go": "package p\n\nimport \"testing\"\n\nfunc TestOne(t *testing.T) {\n\tif One() != 1 {\n\t\tt.Fatal(\"one\")\n\t}\n}\n",
	}
	base := Package{ImportPath: "example.com/m/p", ModulePath: "example.com/m", GoVersion: "1.27"}
	with := func(f func(*Package)) Package { p := base; f(&p); return p }
	return []oracleCase{
		{"plain", plain, with(func(p *Package) {
			p.GoFiles, p.TestGoFiles, p.XTestGoFiles = []string{"p.go"}, []string{"p_test.go"}, []string{"x_test.go"}
		}), Instrument{}, false},
		{"race", plain, with(func(p *Package) {
			p.GoFiles, p.TestGoFiles, p.XTestGoFiles = []string{"p.go"}, []string{"p_test.go"}, []string{"x_test.go"}
		}), Instrument{Race: true}, true},
		{"tags", tagged, with(func(p *Package) { p.GoFiles, p.TestGoFiles = []string{"p.go", "t.go"}, []string{"p_test.go"} }), Instrument{Tags: []string{"vxtag"}}, false},
		{"cgo", cgo, with(func(p *Package) { p.CgoFiles, p.TestGoFiles = []string{"p.go"}, []string{"p_test.go"} }), Instrument{}, true},
	}
}

func buildOracle(t *testing.T, c oracleCase, own bool, dir string) (bin string, data, info, out []byte) {
	t.Helper()
	ownTestMain = own
	t.Cleanup(func() { ownTestMain = false })
	files := map[string]string{"go.mod": "module example.com/m\n\ngo 1.27\n"}
	for k, v := range c.files {
		files[k] = v
	}
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("GOWORK", "off")
	t.Setenv("GOFLAGS", "")
	pkg := c.pkg
	pkg.Dir = filepath.Join(dir, "p")
	bin = filepath.Join(t.TempDir(), "p.test")
	req := Request{Package: pkg, Binary: bin, Work: t.TempDir(), Env: os.Environ(), Instrument: c.in}
	if err := Build(t.Context(), req); err != nil {
		t.Fatalf("%s: %v", c.name, err)
	}
	data, err := os.ReadFile(bin)
	if err != nil {
		t.Fatal(err)
	}
	info, err = exec.CommandContext(t.Context(), "go", "version", "-m", bin).Output()
	if err != nil {
		t.Fatal(err)
	}
	run := exec.CommandContext(t.Context(), bin, "-test.v", "-test.list=.")
	run.Dir = pkg.Dir
	out, err = run.CombinedOutput()
	if err != nil {
		t.Fatalf("%s: %v\n%s", c.name, err, out)
	}
	_, info, _ = bytes.Cut(info, []byte("\n"))
	return bin, data, info, out
}

func TestTheTestMainSourceGoGeneratedLinksTheSameBinaryAsTheOneGenerated(t *testing.T) {
	for _, c := range oracleCases() {
		if c.cgo {
			if _, err := exec.LookPath("gcc"); err != nil {
				t.Fatalf("%s needs a C compiler: %v", c.name, err)
			}
		}
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			_, goBin, goInfo, goOut := buildOracle(t, c, false, dir)
			_, ownBin, ownInfo, ownOut := buildOracle(t, c, true, dir)
			if !bytes.Equal(goBin, ownBin) || !bytes.Equal(goInfo, ownInfo) || !bytes.Equal(goOut, ownOut) {
				t.Fatalf("binaries equal %v, sizes %d and %d\nbuild info:\n%s\nvs\n%s\nlist:\n%s\nvs\n%s", bytes.Equal(goBin, ownBin), len(goBin), len(ownBin), goInfo, ownInfo, goOut, ownOut)
			}
		})
	}
}
