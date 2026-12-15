package prof

import (
	"bytes"
	"cmp"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/audit/internal/golist"
	"github.com/versatile-sh/vxc/audit/internal/stats"
)

func refParseBenchOutput(pkg, out string, procs int) []BenchResult {
	var rs []BenchResult
	at := map[string]int{}
	for _, line := range strings.Split(out, "\n") {
		name, values, ok := refParseBenchLine(line, procs)
		if !ok {
			continue
		}
		i, seen := at[name]
		if !seen {
			i = len(rs)
			at[name] = i
			rs = append(rs, BenchResult{Package: pkg, Name: name})
		}
		rs[i].NsOp = append(rs[i].NsOp, values["ns/op"])
		if v, ok := values["B/op"]; ok {
			rs[i].BytesOp = append(rs[i].BytesOp, v)
		}
		if v, ok := values["allocs/op"]; ok {
			rs[i].AllocsOp = append(rs[i].AllocsOp, v)
		}
	}
	return rs
}

func refParseBenchLine(line string, procs int) (string, map[string]float64, bool) {
	f := strings.Fields(line)
	if len(f) < 4 || len(f)%2 != 0 || !strings.HasPrefix(f[0], "Benchmark") {
		return "", nil, false
	}
	if _, err := strconv.Atoi(f[1]); err != nil {
		return "", nil, false
	}
	values := map[string]float64{}
	for i := 2; i < len(f); i += 2 {
		v, err := strconv.ParseFloat(f[i], 64)
		if err != nil {
			return "", nil, false
		}
		values[f[i+1]] = v
	}
	if _, ok := values["ns/op"]; !ok {
		return "", nil, false
	}
	return benchName(f[0], procs), values, true
}

func TestParseBenchOutputMatchesTheMapParser(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 1))
	pick := func(xs ...string) string { return xs[rng.IntN(len(xs))] }
	accepted := 0
	for range 20000 {
		var b strings.Builder
		for range 1 + rng.IntN(6) {
			b.WriteString(pick("", "", "", " ", "\t", " ", "log: "))
			b.WriteString(pick("BenchmarkA", "BenchmarkA-8", "BenchmarkA-8-8", "BenchmarkB/x=1-8", "BenchmarkB/é-1", "Benchmark", "Unit", "ok", ""))
			b.WriteString(pick("\t", " ", "  \t", " ", ""))
			b.WriteString(pick("100", "100", "100", "1e3", "x", ""))
			for range rng.IntN(5) {
				b.WriteString(pick("\t", " ") + pick("1", "2.5", "1e3", "0x1p4", "1_0", "1e999", "Inf", "abc", "-0") + pick(" ", " ", " ", "") + pick("ns/op", "ns/op", "B/op", "allocs/op", "MB/s", "widgets/op"))
			}
			b.WriteString(pick("\n", "\n", "\n", "\r\n", " \n", ""))
		}
		for _, procs := range []int{1, 8} {
			want, got := refParseBenchOutput("p", b.String(), procs), parseBenchOutput("p", b.String(), procs)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("procs %d: %+v, want %+v\n%q", procs, got, want, b.String())
			}
			accepted += len(want)
		}
	}
	if accepted < 1000 {
		t.Fatalf("only %d results parsed, the inputs test nothing", accepted)
	}
}

func TestBuildBenchBinariesLinksOnlyWhatChanged(t *testing.T) {
	t.Setenv("GOWORK", "off")
	root, dir := t.TempDir(), t.TempDir()
	write := func(name, body string) {
		t.Helper()
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	test := func(pkg string, allocs int) string {
		return fmt.Sprintf("package %s\n\nimport \"testing\"\n\nvar sink []byte\n\nfunc BenchmarkX(b *testing.B) {\n\tfor range b.N {\n\t\tfor range %d {\n\t\t\tsink = make([]byte, 64)\n\t\t}\n\t}\n}\n", pkg, allocs)
	}
	write("go.mod", "module relink\n\ngo 1.22\n")
	write("one/one_test.go", test("one", 1))
	write("a/dup/dup_test.go", test("dup", 1))
	write("b/dup/dup_test.go", test("dup", 1))
	o := BenchOptions{Root: root, Patterns: []string{"./..."}, Count: 1, BenchTime: "1x", BuildDir: dir}.withDefaults()
	run := func() (map[string]os.FileInfo, map[string]float64) {
		t.Helper()
		pkgs, err := golist.LoadFiles(t.Context(), root, "", o.Patterns)
		if err != nil {
			t.Fatal(err)
		}
		bins, err := buildBenchBinaries(t.Context(), o, pkgs, dir)
		if err != nil {
			t.Fatal(err)
		}
		files, allocs := map[string]os.FileInfo{}, map[string]float64{}
		for _, p := range pkgs {
			if files[p.ImportPath], err = os.Stat(bins[p.ImportPath]); err != nil {
				t.Fatal(err)
			}
			rs, err := benchPackage(t.Context(), o, p, bins[p.ImportPath])
			if err != nil || len(rs) != 1 {
				t.Fatalf("%s: results %+v, err %v", p.ImportPath, rs, err)
			}
			allocs[p.ImportPath] = rs[0].AllocsOp[0]
		}
		return files, allocs
	}
	first, _ := run()
	second, _ := run()
	for id := range first {
		if !os.SameFile(first[id], second[id]) {
			t.Errorf("%s was linked again with no change", id)
		}
	}
	write("one/one_test.go", test("one", 3))
	write("b/dup/dup_test.go", test("dup", 5))
	third, allocs := run()
	if want := map[string]float64{"relink/one": 3, "relink/a/dup": 1, "relink/b/dup": 5}; !reflect.DeepEqual(allocs, want) {
		t.Errorf("allocs after the edit = %v, want %v", allocs, want)
	}
	if os.SameFile(second["relink/one"], third["relink/one"]) || !os.SameFile(second["relink/a/dup"], third["relink/a/dup"]) {
		t.Error("want the edited package linked again and the other one kept")
	}
	o.Pgo = "off"
	write("one/one_test.go", test("one", 1))
	if _, allocs := run(); allocs["relink/one"] != 1 {
		t.Errorf("allocs after going back = %v, want 1", allocs["relink/one"])
	}
}

func TestBuildBenchBinariesNamesThePackageThatDoesNotBuildAmongClashes(t *testing.T) {
	t.Setenv("GOWORK", "off")
	root := t.TempDir()
	for name, body := range map[string]string{
		"go.mod":              "module clash\n\ngo 1.22\n",
		"a/util/util_test.go": "package util\n",
		"b/util/util_test.go": "package util\n\nvar x int = \"s\"\n",
		"c/util/util_test.go": "package util\n\nvar y int = \"s\"\n",
		"solo/solo_test.go":   "package solo\n\nvar z int = \"s\"\n",
	} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	o := BenchOptions{Root: root, Patterns: []string{"./..."}}.withDefaults()
	pkgs, err := golist.LoadFiles(t.Context(), root, "", o.Patterns)
	if err != nil || len(pkgs) != 4 {
		t.Fatalf("packages = %d, err = %v", len(pkgs), err)
	}
	_, err = buildBenchBinaries(t.Context(), o, pkgs, t.TempDir())
	if err == nil || !strings.HasPrefix(err.Error(), "bench clash/b/util: go test -c clash/b/util: ") || strings.Contains(err.Error(), "c/util") || strings.Contains(err.Error(), "solo") {
		t.Errorf("err = %v, want only the first clashing package that does not build", err)
	}
}

func TestPGOProfileWeightsLikeRepeatedAdds(t *testing.T) {
	cpu := func(seed int64) *Profile {
		b := NewBuilder([]ValueType{{"samples", "count"}, {"cpu", "nanoseconds"}})
		p := b.p
		for i := range int64(5) {
			id := uint64(i + 1)
			p.Functions = append(p.Functions, &Function{ID: id, Name: fmt.Sprint("f", (i*seed)%4), File: "f.go", StartLine: 1})
			p.Locations = append(p.Locations, &Location{ID: id, Lines: []Line{{FuncID: id, Line: 10*seed + i}}})
			p.Samples = append(p.Samples, Sample{LocationIDs: []uint64{id, 1}, Values: []int64{1, 100*seed + i}})
		}
		p.DurationNanos = seed
		return p
	}
	r := &Result{Tests: []*TestProfile{{Package: "p", Name: "TestCold", cpu: cpu(1)}, {Package: "p", Name: "TestHot", cpu: cpu(2)}, {Package: "p", Name: "TestHotToo", cpu: cpu(3)}}}
	for _, weight := range []int{0, 1, 4} {
		got, err := r.PGOProfile(regexp.MustCompile("Hot"), weight)
		if err != nil {
			t.Fatal(err)
		}
		b := NewBuilder([]ValueType{{"cpu", "nanoseconds"}})
		for i, tp := range r.Tests {
			n := 1
			if i > 0 {
				n = max(weight, 1)
			}
			for range n {
				b.Add(tp.cpu, columnMap(tp.cpu, map[string]int{"cpu": 0}), []Label{{"test", tp.ID()}})
			}
		}
		if want := b.Profile(); !bytes.Equal(got.marshal(), want.marshal()) {
			t.Errorf("weight %d: the profile differs from adding each hot test %d times", weight, weight)
		}
	}
}

func refHodgesLehmann(d []float64, conf float64) (est, lo, hi float64) {
	n := float64(len(d))
	w := make([]float64, 0, len(d)*(len(d)+1)/2)
	for i := range d {
		for j := i; j < len(d); j++ {
			w = append(w, (d[i]+d[j])/2)
		}
	}
	slices.Sort(w)
	z := math.Sqrt2 * math.Erfinv(conf)
	k := max(0, int(math.Round(n*(n+1)/4-z*math.Sqrt(n*(n+1)*(2*n+1)/24))))
	return stats.Median(w), w[k], w[len(w)-1-k]
}

func refWilcoxonP(d []float64) (upper, lower float64) {
	var nz []float64
	for _, x := range d {
		if x != 0 {
			nz = append(nz, x)
		}
	}
	n := len(nz)
	if n == 0 {
		return 1, 1
	}
	idx := make([]int, n)
	for i := range idx {
		idx[i] = i
	}
	slices.SortFunc(idx, func(a, b int) int { return cmp.Compare(math.Abs(nz[a]), math.Abs(nz[b])) })
	rank2 := make([]int, n)
	for i := 0; i < n; {
		j := i
		for j < n && math.Abs(nz[idx[j]]) == math.Abs(nz[idx[i]]) {
			j++
		}
		for k := i; k < j; k++ {
			rank2[idx[k]] = i + j + 1
		}
		i = j
	}
	total := n * (n + 1)
	obs := 0
	for i := range n {
		if nz[i] > 0 {
			obs += rank2[i]
		}
	}
	cnt := make([]float64, total+1)
	cnt[0] = 1
	for _, r := range rank2 {
		for s := total; s >= r; s-- {
			cnt[s] += cnt[s-r]
		}
	}
	var up, low float64
	for s := range cnt {
		if s >= obs {
			up += cnt[s]
		}
		if s <= obs {
			low += cnt[s]
		}
	}
	norm := math.Pow(2, float64(n))
	return math.Min(1, up/norm), math.Min(1, low/norm)
}

func TestPairedStatisticsMatchTheReference(t *testing.T) {
	rng := rand.New(rand.NewPCG(2, 2))
	for i := range 2400 {
		d := make([]float64, 5+rng.IntN(60))
		if i == 2000 {
			d = make([]float64, 400)
		}
		for k := range d {
			switch i % 4 {
			case 0:
				d[k] = rng.NormFloat64() / 10
			case 1:
				d[k] = float64(rng.IntN(7)-3) / 8
			case 2:
				d[k] = float64(rng.IntN(2)) * 0.1
			}
		}
		est, lo, hi := hodgesLehmann(d, benchConfidence)
		wantEst, wantLo, wantHi := refHodgesLehmann(d, benchConfidence)
		up, low := wilcoxonP(d)
		wantUp, wantLow := refWilcoxonP(d)
		got, want := fmt.Sprint(est, lo, hi, up, low), fmt.Sprint(wantEst, wantLo, wantHi, wantUp, wantLow)
		if got != want {
			t.Fatalf("n=%d: %s, want %s\n%v", len(d), got, want, d)
		}
	}
}
