package reach

import "testing"

func fastInput(base, head string, others ...File) Input {
	files := append([]File{{Name: "a.go", Kind: Lib, Src: []byte(head)}}, others...)
	return Input{
		Pkgs:    []Pkg{{Path: "m/a", Files: files}},
		Changes: []Change{{Pkg: "m/a", Kind: Lib, Name: "a.go", Base: []byte(base), Head: []byte(head)}},
	}
}

func TestFastNamesTheBaseLinesOfABodyOnlyChange(t *testing.T) {
	base := "package a\n\nfunc F() int {\n\treturn 1\n}\n\nfunc G() int {\n\treturn 2\n}\n"
	head := "package a\n\nfunc F() int {\n\treturn 3\n}\n\nfunc G() int {\n\treturn 2\n}\n"
	spans, ok := Fast(fastInput(base, head))
	if !ok || len(spans) != 1 || spans[0].File != "m/a/a.go" || spans[0].Start != 3 || spans[0].End != 5 {
		t.Fatalf("got %v ok=%v, want one span m/a/a.go 3-5", spans, ok)
	}
}

func TestFastRefusesWhatNeedsTheFullAnalysis(t *testing.T) {
	cases := map[string][2]string{
		"signature":       {"package a\n\nfunc F() int { return 1 }\n", "package a\n\nfunc F() int64 { return 1 }\n"},
		"package var":     {"package a\n\nvar v int\n\nfunc F() { v = 1 }\n", "package a\n\nvar v int\n\nfunc F() { v = 2 }\n"},
		"init":            {"package a\n\nfunc init() { println(1) }\n", "package a\n\nfunc init() { println(2) }\n"},
		"process state":   {"package a\n\nimport \"os\"\n\nfunc F() { os.Chdir(\"x\") }\n", "package a\n\nimport \"os\"\n\nfunc F() { os.Chdir(\"y\") }\n"},
		"added function":  {"package a\n\nfunc F() {}\n", "package a\n\nfunc F() {}\n\nfunc G() {}\n"},
		"removed content": {"package a\n\nfunc F() {}\n", "package a\n"},
	}
	for name, c := range cases {
		if spans, ok := Fast(fastInput(c[0], c[1])); ok {
			t.Errorf("%s: Fast accepted the change with spans %v", name, spans)
		}
	}
}

func TestFastRefusesARepositoryThatCanRunItsOwnBinary(t *testing.T) {
	base := "package a\n\nfunc F() int { return 1 }\n"
	head := "package a\n\nfunc F() int { return 2 }\n"
	spawner := File{Name: "b.go", Kind: Lib, Src: []byte("package a\n\nimport \"os\"\n\nvar _ = os.Executable\n")}
	if _, ok := Fast(fastInput(base, head, spawner)); ok {
		t.Fatal("Fast accepted a change in a package that can re-run its own binary")
	}
}
