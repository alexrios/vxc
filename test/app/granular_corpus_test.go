package app_test

import (
	"bytes"
	"encoding/json"
	"fmt"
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
)

var corpusModule = map[string]string{
	"closure/closure.go":      "package closure\n\nvar op = func(a int) int { return a * 2 }\n\nvar other = func(a int) int { return a + 10 }\n\nfunc Op(a int) int { return op(a) }\n\nfunc Other(a int) int { return other(a) }\n",
	"closure/closure_test.go": "package closure\n\nimport \"testing\"\n\nfunc TestOp(t *testing.T) {\n\tif Op(3) != 6 {\n\t\tt.Fatal(\"op\")\n\t}\n}\n\nfunc TestOther(t *testing.T) {\n\tif Other(1) != 11 {\n\t\tt.Fatal(\"other\")\n\t}\n}\n\nfunc TestPlain(t *testing.T) {\n\tif 1+1 != 2 {\n\t\tt.Fatal(\"plain\")\n\t}\n}\n",

	"refl/refl.go":      "package refl\n\ntype T struct{}\n\nfunc (T) Hello() int { return 41 }\n\nfunc (T) Bye() int { return 42 }\n\nfunc Plain() int { return 5 }\n",
	"refl/refl_test.go": "package refl\n\nimport (\n\t\"reflect\"\n\t\"testing\"\n)\n\nfunc TestReflectCall(t *testing.T) {\n\tout := reflect.ValueOf(T{}).MethodByName(\"Hello\").Call(nil)\n\tif out[0].Int() != 41 {\n\t\tt.Fatal(\"hello\")\n\t}\n}\n\nfunc TestReflectBye(t *testing.T) {\n\tout := reflect.ValueOf(T{}).MethodByName(\"Bye\").Call(nil)\n\tif out[0].Int() != 42 {\n\t\tt.Fatal(\"bye\")\n\t}\n}\n\nfunc TestPlainCall(t *testing.T) {\n\tif Plain() != 5 {\n\t\tt.Fatal(\"plain\")\n\t}\n}\n",

	"gor/gor.go":      "package gor\n\nfunc Sum(n int) int {\n\tch := make(chan int)\n\tgo func() {\n\t\ttotal := 0\n\t\tfor i := 1; i <= n; i++ {\n\t\t\ttotal += i\n\t\t}\n\t\tch <- total\n\t}()\n\treturn <-ch\n}\n\nfunc Double(n int) int { return n * 2 }\n",
	"gor/gor_test.go": "package gor\n\nimport \"testing\"\n\nfunc TestSum(t *testing.T) {\n\tif Sum(4) != 10 {\n\t\tt.Fatal(\"sum\")\n\t}\n}\n\nfunc TestDouble(t *testing.T) {\n\tif Double(4) != 8 {\n\t\tt.Fatal(\"double\")\n\t}\n}\n",

	"gen/gen.go":      "package gen\n\nfunc Map[T, U any](in []T, f func(T) U) []U {\n\tout := make([]U, 0, len(in))\n\tfor _, v := range in {\n\t\tout = append(out, f(v))\n\t}\n\treturn out\n}\n\nfunc Sum[T ~int | ~int64](in []T) T {\n\tvar s T\n\tfor _, v := range in {\n\t\ts += v\n\t}\n\treturn s\n}\n\nfunc Unrelated() int { return 9 }\n",
	"gen/gen_test.go": "package gen\n\nimport \"testing\"\n\nfunc TestMapInt(t *testing.T) {\n\tif got := Map([]int{1, 2}, func(i int) int { return i * 3 }); got[1] != 6 {\n\t\tt.Fatal(\"map int\")\n\t}\n}\n\nfunc TestMapString(t *testing.T) {\n\tif got := Map([]string{\"a\"}, func(s string) int { return len(s) + 4 }); got[0] != 5 {\n\t\tt.Fatal(\"map string\")\n\t}\n}\n\nfunc TestSumInt64(t *testing.T) {\n\tif Sum([]int64{3, 4}) != 7 {\n\t\tt.Fatal(\"sum\")\n\t}\n}\n\nfunc TestUnrelated(t *testing.T) {\n\tif Unrelated() != 9 {\n\t\tt.Fatal(\"unrelated\")\n\t}\n}\n",

	"emb/emb.go":      "package emb\n\ntype Base struct{ N int }\n\nfunc (b Base) Name() int { return b.N + 1 }\n\nfunc (b *Base) Inc() { b.N += 2 }\n\ntype Derived struct{ Base }\n\ntype Other struct{}\n\nfunc (Other) Name() int { return 100 }\n",
	"emb/emb_test.go": "package emb\n\nimport \"testing\"\n\nfunc TestPromoted(t *testing.T) {\n\td := Derived{Base{4}}\n\tif d.Name() != 5 {\n\t\tt.Fatal(\"name\")\n\t}\n}\n\nfunc TestPromotedPointer(t *testing.T) {\n\td := &Derived{}\n\td.Inc()\n\tif d.N != 2 {\n\t\tt.Fatal(\"inc\")\n\t}\n}\n\nfunc TestOther(t *testing.T) {\n\tif (Other{}).Name() != 100 {\n\t\tt.Fatal(\"other\")\n\t}\n}\n",

	"cfg/cfg.go":      "package cfg\n\nvar loaded = load()\n\nvar limit = compute(3)\n\nfunc load() int { return 3 }\n\nfunc compute(n int) int { return n * 4 }\n\nfunc Loaded() int { return loaded }\n\nfunc Limit() int { return limit }\n\nfunc Free() int { return 21 }\n",
	"cfg/cfg_test.go": "package cfg\n\nimport \"testing\"\n\nfunc TestLoaded(t *testing.T) {\n\tif Loaded() != 3 {\n\t\tt.Fatal(\"loaded\")\n\t}\n}\n\nfunc TestLimit(t *testing.T) {\n\tif Limit() != 12 {\n\t\tt.Fatal(\"limit\")\n\t}\n}\n\nfunc TestFree(t *testing.T) {\n\tif Free() != 21 {\n\t\tt.Fatal(\"free\")\n\t}\n}\n",

	"tmain/tmain.go":      "package tmain\n\nvar state int\n\nfunc Setup() { state = 7 }\n\nfunc State() int { return state }\n\nfunc Pure() int { return 2 }\n",
	"tmain/tmain_test.go": "package tmain\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc TestMain(m *testing.M) {\n\tSetup()\n\tos.Exit(m.Run())\n}\n\nfunc TestState(t *testing.T) {\n\tif State() != 7 {\n\t\tt.Fatal(\"state\")\n\t}\n}\n\nfunc TestPure(t *testing.T) {\n\tif Pure() != 2 {\n\t\tt.Fatal(\"pure\")\n\t}\n}\n",

	"xt/xt.go":      "package xt\n\nfunc Inc(a int) int { return a + 1 }\n\nfunc Dec(a int) int { return a - 1 }\n",
	"xt/xt_test.go": "package xt_test\n\nimport (\n\t\"testing\"\n\n\t\"example.com/m/xt\"\n)\n\nfunc TestInc(t *testing.T) {\n\tif xt.Inc(1) != 2 {\n\t\tt.Fatal(\"inc\")\n\t}\n}\n\nfunc TestDec(t *testing.T) {\n\tif xt.Dec(1) != 0 {\n\t\tt.Fatal(\"dec\")\n\t}\n}\n",

	"lk/hid/hid.go": "package hid\n\nfunc Secret() int { return 11 }\n\nfunc Other() int { return 12 }\n",
	"lk/lk.go":      "package lk\n\nimport (\n\t_ \"unsafe\"\n\n\t_ \"example.com/m/lk/hid\"\n)\n\n//go:linkname secret example.com/m/lk/hid.Secret\nfunc secret() int\n\nfunc Reach() int { return secret() }\n\nfunc Plain() int { return 4 }\n",
	"lk/lk.s":       "",
	"lk/lk_test.go": "package lk\n\nimport \"testing\"\n\nfunc TestReach(t *testing.T) {\n\tif Reach() != 11 {\n\t\tt.Fatal(\"reach\")\n\t}\n}\n\nfunc TestPlain(t *testing.T) {\n\tif Plain() != 4 {\n\t\tt.Fatal(\"plain\")\n\t}\n}\n",

	"cst/cst.go":      "package cst\n\nconst Limit = 5\n\nconst Shared = 7\n\ntype Kind int\n\nconst (\n\tA Kind = iota + 1\n\tB\n)\n\nfunc UseLimit() int { return Limit }\n\nfunc UseShared() int { return Shared * 2 }\n\nfunc UseKind(k Kind) int { return int(k) * 10 }\n",
	"cst/cst_test.go": "package cst\n\nimport \"testing\"\n\nfunc TestLimit(t *testing.T) {\n\tif UseLimit() != 5 {\n\t\tt.Fatal(\"limit\")\n\t}\n}\n\nfunc TestShared(t *testing.T) {\n\tif UseShared() != 14 || Shared != 7 {\n\t\tt.Fatal(\"shared\")\n\t}\n}\n\nfunc TestKind(t *testing.T) {\n\tif UseKind(B) != 20 {\n\t\tt.Fatal(\"kind\")\n\t}\n}\n",

	"data/data.go":         "package data\n\nimport _ \"embed\"\n\n//go:embed note.txt\nvar Note string\n\nfunc Len() int { return len(Note) }\n\nfunc Free() int { return 1 }\n",
	"data/note.txt":        "hello\n",
	"data/testdata/in.txt": "12\n",
	"data/data_test.go":    "package data\n\nimport (\n\t\"os\"\n\t\"strings\"\n\t\"testing\"\n)\n\nfunc TestEmbed(t *testing.T) {\n\tif Len() != 6 {\n\t\tt.Fatal(\"embed\")\n\t}\n}\n\nfunc TestTestdata(t *testing.T) {\n\tb, err := os.ReadFile(\"testdata/in.txt\")\n\tif err != nil || strings.TrimSpace(string(b)) != \"12\" {\n\t\tt.Fatal(\"testdata\")\n\t}\n}\n\nfunc TestFree(t *testing.T) {\n\tif Free() != 1 {\n\t\tt.Fatal(\"free\")\n\t}\n}\n",

	"reg/reg.go":      "package reg\n\nvar table = map[string]int{}\n\nfunc init() {\n\ttable[\"a\"] = 1\n\ttable[\"b\"] = 2\n\ttable[\"c\"] = 3\n}\n\nfunc Get(k string) int { return table[k] }\n\nfunc Free() int { return 8 }\n",
	"reg/reg_test.go": "package reg\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {\n\tif Get(\"a\") != 1 {\n\t\tt.Fatal(\"a\")\n\t}\n}\n\nfunc TestB(t *testing.T) {\n\tif Get(\"b\") != 2 {\n\t\tt.Fatal(\"b\")\n\t}\n}\n\nfunc TestC(t *testing.T) {\n\tif Get(\"c\") != 3 {\n\t\tt.Fatal(\"c\")\n\t}\n}\n\nfunc TestFree(t *testing.T) {\n\tif Free() != 8 {\n\t\tt.Fatal(\"free\")\n\t}\n}\n",

	"shape/shape.go":      "package shape\n\ntype Shape interface{ Area() int }\n\ntype Sq struct{ N int }\n\nfunc (s Sq) Area() int { return s.N * s.N }\n\ntype Rect struct{ W, H int }\n\nfunc (r Rect) Area() int { return r.W * r.H }\n\nfunc Total(shapes ...Shape) int {\n\tsum := 0\n\tfor _, s := range shapes {\n\t\tsum += s.Area()\n\t}\n\treturn sum\n}\n\nfunc Double(n int) int { return n * 2 }\n",
	"shape/shape_test.go": "package shape\n\nimport \"testing\"\n\nfunc TestSq(t *testing.T) {\n\tif Total(Sq{3}) != 9 {\n\t\tt.Fatal(\"sq\")\n\t}\n}\n\nfunc TestRect(t *testing.T) {\n\tif Total(Rect{2, 3}) != 6 {\n\t\tt.Fatal(\"rect\")\n\t}\n}\n\nfunc TestDouble(t *testing.T) {\n\tif Double(4) != 8 {\n\t\tt.Fatal(\"double\")\n\t}\n}\n",
	"once/once.go":        "package once\n\nimport \"sync\"\n\nvar o sync.Once\n\nvar v int\n\nfunc Get() int {\n\to.Do(func() { v = 7 })\n\treturn v\n}\n\nfunc Free() int { return 3 }\n",
	"once/once_test.go":   "package once\n\nimport \"testing\"\n\nfunc TestGet(t *testing.T) {\n\tif Get() != 7 {\n\t\tt.Fatal(\"get\")\n\t}\n}\n\nfunc TestGetAgain(t *testing.T) {\n\tif Get()+1 != 8 {\n\t\tt.Fatal(\"again\")\n\t}\n}\n\nfunc TestFree(t *testing.T) {\n\tif Free() != 3 {\n\t\tt.Fatal(\"free\")\n\t}\n}\n",

	"fvar/fvar.go":      "package fvar\n\nvar Hook = func() int { return 1 }\n\nfunc Run() int { return Hook() * 1 }\n\nfunc Free() int { return 6 }\n",
	"fvar/fvar_test.go": "package fvar\n\nimport \"testing\"\n\nfunc TestDefault(t *testing.T) {\n\tif Run() != 1 {\n\t\tt.Fatal(\"default\")\n\t}\n}\n\nfunc TestReassigned(t *testing.T) {\n\told := Hook\n\tHook = func() int { return 5 }\n\tdefer func() { Hook = old }()\n\tif Run() != 5 {\n\t\tt.Fatal(\"reassigned\")\n\t}\n}\n\nfunc TestFree(t *testing.T) {\n\tif Free() != 6 {\n\t\tt.Fatal(\"free\")\n\t}\n}\n",

	"fuzz/fuzz.go":      "package fuzz\n\nfunc Add(a, b int) int { return a + b }\n\nfunc Free() int { return 4 }\n",
	"fuzz/fuzz_test.go": "package fuzz\n\nimport \"testing\"\n\nfunc FuzzAdd(f *testing.F) {\n\tf.Add(1, 2)\n\tf.Fuzz(func(t *testing.T, a, b int) {\n\t\tif Add(a, b) != a+b {\n\t\t\tt.Fatal(\"add\")\n\t\t}\n\t})\n}\n\nfunc TestFree(t *testing.T) {\n\tif Free() != 4 {\n\t\tt.Fatal(\"free\")\n\t}\n}\n",

	"exm/exm.go":      "package exm\n\nfunc Value() int { return 42 }\n\nfunc Free() int { return 9 }\n",
	"exm/exm_test.go": "package exm\n\nimport (\n\t\"fmt\"\n\t\"testing\"\n)\n\nfunc ExampleValue() {\n\tfmt.Println(Value())\n\t// Output: 42\n}\n\nfunc TestFree(t *testing.T) {\n\tif Free() != 9 {\n\t\tt.Fatal(\"free\")\n\t}\n}\n",

	"bench/bench.go":      "package bench\n\nfunc Work(n int) int { return n * 3 }\n\nfunc Free() int { return 2 }\n",
	"bench/bench_test.go": "package bench\n\nimport \"testing\"\n\nfunc BenchmarkWork(b *testing.B) {\n\tfor i := 0; i < b.N; i++ {\n\t\tif Work(2) != 6 {\n\t\t\tb.Fatal(\"work\")\n\t\t}\n\t}\n}\n\nfunc TestFree(t *testing.T) {\n\tif Free() != 2 {\n\t\tt.Fatal(\"free\")\n\t}\n}\n",

	"mval/mval.go":      "package mval\n\ntype T struct{ n int }\n\nfunc (t T) Get() int { return t.n + 1 }\n\nfunc Apply(f func() int) int { return f() }\n\nfunc Free() int { return 8 }\n",
	"mval/mval_test.go": "package mval\n\nimport \"testing\"\n\nfunc TestValue(t *testing.T) {\n\tf := T{4}.Get\n\tif Apply(f) != 5 {\n\t\tt.Fatal(\"value\")\n\t}\n}\n\nfunc TestExpression(t *testing.T) {\n\tf := T.Get\n\tif f(T{1}) != 2 {\n\t\tt.Fatal(\"expression\")\n\t}\n}\n\nfunc TestFree(t *testing.T) {\n\tif Free() != 8 {\n\t\tt.Fatal(\"free\")\n\t}\n}\n"}

var cgoFiles = map[string]string{
	"cg/cg.go":      "package cg\n\n/*\nstatic int twice(int a) { return a * 2; }\n*/\nimport \"C\"\n\nfunc Twice(a int) int { return int(C.twice(C.int(a))) + 0 }\n\nfunc Plus(a int) int { return a + 1 }\n\nfunc Free() int { return 5 }\n",
	"cg/cg_test.go": "package cg\n\nimport \"testing\"\n\nfunc TestTwice(t *testing.T) {\n\tif Twice(4) != 8 {\n\t\tt.Fatal(\"twice\")\n\t}\n}\n\nfunc TestPlus(t *testing.T) {\n\tif Plus(1) != 2 {\n\t\tt.Fatal(\"plus\")\n\t}\n}\n\nfunc TestFree(t *testing.T) {\n\tif Free() != 5 {\n\t\tt.Fatal(\"free\")\n\t}\n}\n",
}

var classFlags = map[string][]string{"bench": {"-bench=.", "-benchtime=1x"}}

func corpusFiles(t *testing.T) map[string]string {
	t.Helper()
	out := maps.Clone(corpusModule)
	if _, err := exec.LookPath("gcc"); err == nil {
		maps.Copy(out, cgoFiles)
	} else if os.Getenv("CI") == "true" {
		t.Fatal("the cg fault class needs a C compiler and gcc is not on PATH")
	} else {
		t.Log("cg fault class skipped: no C compiler on PATH")
	}
	return out
}

type corpusFault struct {
	file, from, to, class string
	at                    int
}

type corpusEvent struct {
	Action      string
	Package     string
	Test        string
	FailedBuild string
}

func corpusFaults(files map[string]string) []corpusFault {
	out := tokenFaults(files, func(name string) string { return strings.SplitN(name, "/", 2)[0] })
	out = append(out,
		corpusFault{file: "data/note.txt", from: "hello", to: "hellooo", class: "data", at: 0},
		corpusFault{file: "data/testdata/in.txt", from: "12", to: "13", class: "data", at: 0})
	return out
}

func tokenFaults(files map[string]string, class func(string) string) []corpusFault {
	var out []corpusFault
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		src := files[name]
		fset := token.NewFileSet()
		file := fset.AddFile(name, fset.Base(), len(src))
		var s scanner.Scanner
		s.Init(file, []byte(src), nil, 0)
		for {
			pos, tok, lit := s.Scan()
			if tok == token.EOF {
				break
			}
			off := file.Offset(pos)
			class := class(name)
			switch tok {
			case token.INT:
				n, err := strconv.ParseInt(lit, 0, 64)
				if err == nil {
					out = append(out, corpusFault{file: name, from: lit, to: strconv.FormatInt(n+1, 10), class: class, at: off}, corpusFault{file: name, from: lit, to: strconv.FormatInt(n+3, 10), class: class, at: off}, corpusFault{file: name, from: lit, to: strconv.FormatInt(n+7, 10), class: class, at: off})
				}
			case token.ADD:
				out = append(out, corpusFault{file: name, from: "+", to: "-", class: class, at: off})
			case token.SUB:
				out = append(out, corpusFault{file: name, from: "-", to: "+", class: class, at: off})
			case token.MUL:
				out = append(out, corpusFault{file: name, from: "*", to: "+", class: class, at: off})
			case token.LEQ:
				out = append(out, corpusFault{file: name, from: "<=", to: "<", class: class, at: off})
			case token.EQL:
				out = append(out, corpusFault{file: name, from: "==", to: "!=", class: class, at: off})
			}
		}
	}
	return out
}

func corpusRun(t *testing.T, dir string, args []string, oracle bool, flags ...string) (ran, failed map[string]bool, buildFailed bool) {
	t.Helper()
	var out []byte
	if oracle {
		cmd := exec.CommandContext(t.Context(), "go", slices.Concat([]string{"test", "-json", "-count=1"}, flags, args)...)
		cmd.Dir = dir
		out, _ = cmd.Output()
	} else {
		_, got, _ := run(t, dir, slices.Concat([]string{"-since", "HEAD", "-granularity", "test", "-no-cache"}, args, []string{"--", "-json", "-count=1"}, flags)...)
		out = []byte(got)
	}
	ran, failed = map[string]bool{}, map[string]bool{}
	for _, line := range bytes.Split(out, []byte("\n")) {
		var e corpusEvent
		if json.Unmarshal(line, &e) != nil {
			continue
		}
		key := e.Package + "|" + e.Test
		switch {
		case e.FailedBuild != "":
			buildFailed = true
		case e.Action == "run" && !strings.Contains(e.Test, "/"):
			ran[key] = true
		case e.Action == "fail" && !strings.Contains(e.Test, "/"):
			failed[key] = true
		}
	}
	return ran, failed, buildFailed
}

func TestTestGranularityHasNoFalseNegativeOverTheFaultCorpus(t *testing.T) {
	if testing.Short() {
		t.Skip("a corpus of generated faults, a go test and a vxtest run each")
	}
	dir := repo(t)
	files := corpusFiles(t)
	write(t, dir, files)
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "corpus")
	faults := corpusFaults(files)
	if len(faults) < 100 {
		t.Fatalf("the corpus has %d faults, want at least 100", len(faults))
	}
	type outcome struct {
		skipped, applied    bool
		wantRan, gotRan     int
		inPackage, detected int
		missed              int
	}
	outcomes := make([]outcome, len(faults))
	t.Run("faults", func(t *testing.T) {
		for i, f := range faults {
			src := files[f.file]
			if src[f.at:f.at+len(f.from)] != f.from {
				t.Fatalf("fault offset %d of %s is %q, not %q", f.at, f.file, src[f.at:f.at+len(f.from)], f.from)
			}
			t.Run(fmt.Sprintf("%03d %s %s->%s at %d", i, f.file, f.from, f.to, f.at), func(t *testing.T) {
				t.Parallel()
				work := filepath.Join(t.TempDir(), "m")
				git(t, filepath.Dir(work), "clone", "-q", dir, work)
				write(t, work, map[string]string{f.file: src[:f.at] + f.to + src[f.at+len(f.from):]})
				wantRan, wantFailed, broken := corpusRun(t, work, []string{"./..."}, true, classFlags[f.class]...)
				if broken {
					outcomes[i].skipped = true
					return
				}
				gotRan, gotFailed, _ := corpusRun(t, work, []string{"./..."}, false, classFlags[f.class]...)
				o := &outcomes[i]
				o.applied, o.wantRan, o.gotRan = true, len(wantRan), len(gotRan)
				for k := range wantRan {
					if strings.HasPrefix(k, "example.com/m/"+f.class+"|") {
						o.inPackage++
					}
				}
				for k := range wantFailed {
					if pkg, test, _ := strings.Cut(k, "|"); test == "" && packageHasFailedTest(wantFailed, pkg) {
						continue
					}
					o.detected++
					if !gotFailed[k] {
						o.missed++
						t.Errorf("false negative: %s %s -> %s at %d: go test fails %s, vxtest does not (ran %d of %d)", f.file, f.from, f.to, f.at, k, len(gotRan), len(wantRan))
					}
				}
			})
		}
	})
	var total, applied, skipped, missed, detected, suite, ranTotal, pkgSuite int
	classes := map[string][5]int{}
	for i, f := range faults {
		o := outcomes[i]
		total++
		if o.skipped {
			skipped++
			continue
		}
		if !o.applied {
			continue
		}
		applied++
		c := classes[f.class]
		c[0]++
		suite += o.wantRan
		ranTotal += o.gotRan
		c[1] += o.gotRan
		c[3] += o.inPackage
		pkgSuite += o.inPackage
		detected += o.detected
		missed += o.missed
		c[4] += o.detected
		c[2] += o.missed
		classes[f.class] = c
	}
	var names []string
	for c := range classes {
		names = append(names, c)
	}
	slices.Sort(names)
	for _, c := range names {
		t.Logf("class %-8s faults %3d tests run %4d of %4d in the package, failing tests detected %d, false negatives %d", c, classes[c][0], classes[c][1], classes[c][3], classes[c][4], classes[c][2])
		if classes[c][4] == 0 {
			t.Errorf("class %s: go test detected no failing test over %d faults, so the oracle proves nothing for it", c, classes[c][0])
		}
	}
	rate := 0.0
	if suite > 0 {
		rate = 100 * float64(suite-ranTotal) / float64(suite)
	}
	t.Logf("faults %d, applied %d, build-broken skipped %d, failing tests detected by go test %d, missed by vxtest %d; vxtest ran %d of %d tests (narrowing %.1f%%); package granularity would run %d tests, test granularity %d", total, applied, skipped, detected, missed, ranTotal, suite, rate, pkgSuite, ranTotal)
	if c := classes["shape"]; c[1] >= c[3] {
		t.Errorf("the interface class ran %d tests of the %d in its package: no narrowing", c[1], c[3])
	}
	if applied < 100 {
		t.Errorf("only %d faults applied", applied)
	}
}

func packageHasFailedTest(failed map[string]bool, pkg string) bool {
	for k := range failed {
		if p, test, _ := strings.Cut(k, "|"); p == pkg && test != "" {
			return true
		}
	}
	return false
}
