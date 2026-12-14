package conformance

import (
	"fmt"
	"strings"
)

func golangci(name, category, tags, rules, summary string, files ...string) gen {
	return gen{name: name, tool: "vxlint", peers: "golangci-lint", category: category, tags: tags, rules: rules, summary: summary,
		files: append([]string{"go.mod", gomod("example.com/m")}, files...)}
}

func golangciScenarios() []gen {
	return concat(noInitScenarios(), forbidCallScenarios(), denyImportScenarios(), nolintScenarios(), lintEdgeScenarios(), hostedScenarios(), unappliedKeyScenarios(), wrapcheckScenarios(), missingLinterScenarios(), uniqPairScenarios(), wslV5Scenarios(), typecheckCgoScenarios(), v1SelectionScenarios(), unqueryvetScenarios())
}

func concat(lists ...[]gen) []gen {
	var out []gen
	for _, l := range lists {
		out = append(out, l...)
	}
	return out
}

func noInitScenarios() []gen {
	bodies := []struct{ name, src, summary string }{
		{"empty", "func init() {}\n", "an empty init"},
		{"body", "var n int\n\nfunc init() {\n\tn = 1\n}\n", "an init that sets a variable"},
		{"two", "func init() {}\n\nfunc init() {}\n", "two inits in one file, each reported"},
		{"after-decls", "type T struct{ A int }\n\nconst c = 1\n\nfunc init() { _ = T{A: c} }\n", "an init after a type and a const"},
		{"documented", "// init sets up nothing.\nfunc init() {}\n", "an init with a doc comment"},
		{"generic-file", "type L[T any] []T\n\nfunc (l L[T]) Len() int { return len(l) }\n\nfunc init() { _ = L[int]{}.Len() }\n", "an init in a file with a generic type"},
		{"closure", "var f func()\n\nfunc init() {\n\tf = func() {}\n}\n", "an init that assigns a closure"},
		{"labels", "func init() {\nouter:\n\tfor {\n\t\tfor {\n\t\t\tbreak outer\n\t\t}\n\t}\n}\n", "an init with a labelled break"},
		{"one-line-many", "func a() {}; func init() { a() }\n", "an init on the line of another function"},
	}
	var out []gen
	for _, b := range bodies {
		out = append(out, golangci("no-init/lib-"+b.name, Finding, "no-init", "no-init", b.summary+" in a library package", "a.go", "package m\n\n"+b.src))
	}
	for _, b := range bodies[:4] {
		out = append(out,
			golangci("no-init/main-"+b.name, Finding, "no-init main", "no-init", b.summary+" in a main package under cmd/", "cmd/x/main.go", "package main\n\n"+b.src+"\nfunc main() {}\n"),
			golangci("no-init/test-"+b.name, Finding, "no-init test-file", "no-init", b.summary+" in a test file", "a.go", "package m\n", "a_test.go", "package m\n\n"+b.src),
			golangci("no-init/xtest-"+b.name, Finding, "no-init test-file", "no-init", b.summary+" in an external test package", "a.go", "package m\n", "a_test.go", "package m_test\n\n"+b.src),
		)
	}
	clean := []struct{ name, src, summary string }{
		{"method", "type T struct{}\n\nfunc (T) init() {}\n", "a method named init"},
		{"exported", "func Init() {}\n", "a function named Init"},
		{"prefixed", "func initAll() {}\n\nvar _ = initAll\n", "a function whose name starts with init"},
		{"local-closure", "func f() {\n\tinit := func() {}\n\tinit()\n}\n\nvar _ = f\n", "a local variable named init"},
		{"field", "type T struct{ init func() }\n\nvar _ = T{init: func() {}}\n", "a struct field named init"},
	}
	for _, c := range clean {
		out = append(out, golangci("no-init/clean-"+c.name, Success, "no-init", "no-init", c.summary+" is not an init function", "a.go", "package m\n\n"+c.src))
	}
	out = append(out,
		golangci("no-init/nested-package", Finding, "no-init layout", "no-init", "init in a nested package", "a.go", "package m\n", "internal/x/x.go", "package x\n\nfunc init() {}\n"),
		golangci("no-init/several-files", Finding, "no-init", "no-init", "inits in three files of one package", "a.go", "package m\n\nfunc init() {}\n", "b.go", "package m\n\nfunc init() {}\n", "c.go", "package m\n\nfunc init() {}\n"),
		golangci("no-init/testdata-skipped", Success, "no-init layout", "no-init", "init under testdata is not linted", "a.go", "package m\n", "testdata/x.go", "package x\n\nfunc init() {}\n"),
		golangci("no-init/underscore-dir", Success, "no-init layout", "no-init", "init under a folder starting with _ is not linted", "a.go", "package m\n", "_old/x.go", "package x\n\nfunc init() {}\n"),
		golangci("no-init/dot-dir", Success, "no-init layout", "no-init", "init under a folder starting with . is not linted", "a.go", "package m\n", ".old/x.go", "package x\n\nfunc init() {}\n"),
		golangci("no-init/nested-module", Success, "no-init layout", "no-init", "init in a nested module is outside ./...", "a.go", "package m\n", "sub/go.mod", gomod("example.com/sub"), "sub/x.go", "package x\n\nfunc init() {}\n"),
		golangci("no-init/vendor-skipped", Success, "no-init layout", "no-init", "init in a vendor folder without modules.txt is outside ./...", "a.go", "package m\n", "vendor/example.com/v/v.go", "package v\n\nfunc init() {}\n"),
	)
	return out
}

func forbidCallScenarios() []gen {
	uses := []struct{ name, imports, src, summary string }{
		{"println", `"fmt"`, "func F() { fmt.Println(\"x\") }\n", "fmt.Println"},
		{"printf", `"fmt"`, "func F() { fmt.Printf(\"%d\", 1) }\n", "fmt.Printf"},
		{"print", `"fmt"`, "func F() { fmt.Print(1, 2) }\n", "fmt.Print"},
		{"background", `"context"`, "func F() context.Context { return context.Background() }\n", "context.Background"},
		{"todo", `"context"`, "func F() context.Context { return context.TODO() }\n", "context.TODO"},
		{"alias", `f "fmt"`, "func F() { f.Println() }\n", "fmt.Println through an import alias"},
		{"value", `"fmt"`, "var P = fmt.Println\n", "fmt.Println as a function value"},
		{"argument", `"fmt"`, "func call(f func(...any) (int, error)) { _, _ = f() }\n\nfunc F() { call(fmt.Print) }\n", "fmt.Print passed as an argument"},
		{"defer", `"fmt"`, "func F() { defer fmt.Println() }\n", "a deferred fmt.Println"},
		{"go", `"fmt"`, "func F() { go fmt.Println() }\n", "fmt.Println in a go statement"},
		{"closure", `"fmt"`, "func F() func() { return func() { fmt.Println() } }\n", "fmt.Println inside a closure"},
		{"two", "\"context\"\n\t\"fmt\"", "func F() { fmt.Println(context.TODO()) }\n", "two forbidden calls in one expression"},
		{"method-chain", `"context"`, "func F() { _ = context.Background().Err() }\n", "context.Background with a method call on its result"},
		{"struct-field", `"fmt"`, "type T struct{ P func(...any) (int, error) }\n\nvar V = T{P: fmt.Println}\n", "fmt.Println in a composite literal"},
		{"generic", `"fmt"`, "func F[T any](v T) { fmt.Println(v) }\n", "fmt.Println in a generic function"},
		{"method", `"fmt"`, "type T struct{}\n\nfunc (T) M() { fmt.Printf(\"\") }\n", "fmt.Printf in a method"},
		{"switch", `"fmt"`, "func F(n int) {\n\tswitch n {\n\tcase 1:\n\t\tfmt.Println(n)\n\t}\n}\n", "fmt.Println in a switch case"},
	}
	var out []gen
	for _, u := range uses {
		src := "package m\n\nimport (\n\t" + u.imports + "\n)\n\n" + u.src
		out = append(out, golangci("forbid-call/lib-"+u.name, Finding, "forbid-call", "forbid-call", u.summary+" in a library package", "a.go", src))
	}
	for _, u := range uses[:5] {
		src := "package m\n\nimport (\n\t" + u.imports + "\n)\n\n" + u.src
		out = append(out,
			golangci("forbid-call/cmd-"+u.name, Success, "forbid-call exclusion", "forbid-call", u.summary+" under cmd/ is allowed", "cmd/x/x.go", strings.Replace(src, "package m", "package x", 1)),
			golangci("forbid-call/test-"+u.name, Finding, "forbid-call test-file", "forbid-call", u.summary+" in a test file is reported, as run.tests defaults to true", "a.go", "package m\n", "a_test.go", src),
		)
	}
	out = append(out,
		golangci("forbid-call/app-dir", Success, "forbid-call exclusion", "forbid-call", "fmt.Println under app/ is allowed", "app/a.go", "package app\n\nimport \"fmt\"\n\nfunc F() { fmt.Println() }\n"),
		golangci("forbid-call/main-go", Success, "forbid-call exclusion", "forbid-call", "fmt.Println in a file named main.go is allowed", "main.go", "package main\n\nimport \"fmt\"\n\nfunc main() { fmt.Println() }\n"),
		golangci("forbid-call/main-package-other-file", Finding, "forbid-call", "forbid-call", "fmt.Println in a main package file not named main.go and outside cmd/", "main.go", "package main\n\nfunc main() { run() }\n", "run.go", "package main\n\nimport \"fmt\"\n\nfunc run() { fmt.Println() }\n"),
		golangci("forbid-call/nested-cmd", Success, "forbid-call exclusion", "forbid-call", "a cmd folder deeper in the tree is excluded too", "tools/cmd/x/x.go", "package x\n\nimport \"fmt\"\n\nfunc F() { fmt.Println() }\n"),
		golangci("forbid-call/command-dir", Finding, "forbid-call", "forbid-call", "a folder named command is not cmd", "command/x.go", "package command\n\nimport \"fmt\"\n\nfunc F() { fmt.Println() }\n"),
		golangci("forbid-call/sprintf", Success, "forbid-call", "forbid-call", "fmt.Sprintf is not forbidden", "a.go", "package m\n\nimport \"fmt\"\n\nfunc F() string { return fmt.Sprintf(\"%d\", 1) }\n"),
		golangci("forbid-call/fprintln", Success, "forbid-call", "forbid-call", "fmt.Fprintln is not forbidden", "a.go", "package m\n\nimport (\n\t\"fmt\"\n\t\"io\"\n)\n\nfunc F(w io.Writer) { fmt.Fprintln(w) }\n"),
		golangci("forbid-call/with-cancel", Success, "forbid-call", "forbid-call", "context.WithCancel is not forbidden", "a.go", "package m\n\nimport \"context\"\n\nfunc F(ctx context.Context) { _, c := context.WithCancel(ctx); c() }\n"),
		golangci("forbid-call/local-print", Success, "forbid-call", "forbid-call", "a local function named Println is not fmt.Println", "a.go", "package m\n\nfunc Println() {}\n\nfunc F() { Println() }\n"),
		golangci("forbid-call/local-fmt-package", Finding, "forbid-call", "forbid-call", "a module package named fmt matches the pattern too: forbidigo matches the package name", "a.go", "package m\n\nimport \"example.com/m/fmt\"\n\nfunc F() { fmt.Println() }\n", "fmt/fmt.go", "package fmt\n\n// Println prints nothing.\nfunc Println() {}\n"),
		golangci("forbid-call/generated", Success, "forbid-call generated", "forbid-call", "fmt.Println in a generated file is skipped", "a.go", "// Code generated by gen. DO NOT EDIT.\n\npackage m\n\nimport \"fmt\"\n\nfunc F() { fmt.Println() }\n"),
		golangci("forbid-call/shadowed-import", Edge, "forbid-call", "forbid-call", "a local variable named fmt shadows the import: neither tool reports it",
			"a.go", "package m\n\nimport \"fmt\"\n\nvar _ = fmt.Sprint\n\ntype printer struct{}\n\nfunc (printer) Println() {}\n\nfunc F() {\n\tfmt := printer{}\n\tfmt.Println()\n}\n"),
	)
	for _, cfg := range []struct{ name, vx, gc, src, category, summary string }{
		{"custom-pattern", "    patterns:\n      - match: '^os\\.Exit$'\n        message: return an error to main\n", "        - pattern: '^os\\.Exit$'\n          msg: return an error to main\n",
			"package m\n\nimport (\n\t\"fmt\"\n\t\"os\"\n)\n\nfunc F() { fmt.Println(); os.Exit(1) }\n", Finding, "a configured os.Exit pattern replaces the defaults"},
		{"custom-pattern-no-message", "    patterns:\n      - match: '^strings\\.Title$'\n", "        - pattern: '^strings\\.Title$'\n",
			"package m\n\nimport \"strings\"\n\nfunc F() string { return strings.Title(\"x\") }\n", Finding, "a configured pattern without a message"},
		{"custom-pattern-regexp", "    patterns:\n      - match: '^errors\\.(New|Join)$'\n        message: wrap a sentinel\n", "        - pattern: '^errors\\.(New|Join)$'\n          msg: wrap a sentinel\n",
			"package m\n\nimport \"errors\"\n\nvar A, B = errors.New(\"a\"), errors.Join(nil)\n", Finding, "a configured alternation pattern"},
		{"custom-pattern-overlap", "    patterns:\n      - match: '^fmt\\.Print.*$'\n        message: first\n      - match: '^fmt\\.Println$'\n        message: second\n", "        - pattern: '^fmt\\.Print.*$'\n          msg: first\n        - pattern: '^fmt\\.Println$'\n          msg: second\n",
			"package m\n\nimport \"fmt\"\n\nfunc F() { fmt.Println() }\n", Finding, "two patterns that match the same call"},
		{"custom-pattern-clean", "    patterns:\n      - match: '^os\\.Exit$'\n", "        - pattern: '^os\\.Exit$'\n",
			"package m\n\nimport \"fmt\"\n\nfunc F() { fmt.Println() }\n", Success, "fmt.Println is allowed once the patterns are replaced"},
	} {
		out = append(out, golangci("forbid-call/config-"+cfg.name, cfg.category, "forbid-call config", "forbid-call", cfg.summary,
			"a.go", cfg.src,
			".vxlint.yml", "uniq-by-line: false\noptions:\n  forbid-call:\n"+cfg.vx,
			".golangci.yml", "version: \"2\"\nlinters:\n  default: none\n  enable: [forbidigo]\n  settings:\n    forbidigo:\n      analyze-types: true\n      forbid:\n"+cfg.gc+"issues:\n  uniq-by-line: false\n"))
	}
	return out
}

func denyImportScenarios() []gen {
	stub := func(path string) []string {
		return []string{"stub/" + path + "/go.mod", gomod(path), "stub/" + path + "/x.go", "package " + last(path) + "\n\n// X is a stub.\nfunc X() {}\n"}
	}
	withStub := func(path, sub string) []string {
		mod := gomod("example.com/m") + "\nrequire " + path + " v0.0.0\n\nreplace " + path + " => ./stub/" + path + "\n"
		files := append([]string{"go.mod", mod}, stub(path)...)
		if sub != "" {
			files = append(files, "stub/"+path+"/"+sub+"/x.go", "package "+last(sub)+"\n\n// X is a stub.\nfunc X() {}\n")
		}
		return files
	}
	dep := func(name, category, summary, path, sub string, files ...string) gen {
		return gen{name: "deny-import/" + name, tool: "vxlint", peers: "golangci-lint", category: category, tags: "deny-import", rules: "deny-import", summary: summary,
			files: append(withStub(path, sub), files...)}
	}
	var out []gen
	for _, imp := range []struct{ name, spec, use, summary string }{
		{"log", `"log"`, "log.Print()", "the standard log package"},
		{"log-alias", `l "log"`, "l.Print()", "log under an alias"},
		{"log-blank", `_ "log"`, "", "a blank import of log"},
		{"log-dot", `. "log"`, "Print()", "a dot import of log"},
		{"log-grouped", "\"strings\"\n\t\"log\"", "log.Print(strings.ToUpper(\"\"))", "log in a group with an allowed import"},
	} {
		body := "package m\n\nimport (\n\t" + imp.spec + "\n)\n"
		if imp.use != "" {
			body += "\nfunc F() { " + imp.use + " }\n"
		}
		out = append(out,
			golangci("deny-import/lib-"+imp.name, Finding, "deny-import", "deny-import", imp.summary+" in a library package", "a.go", body),
			golangci("deny-import/cmd-"+imp.name, Success, "deny-import exclusion", "deny-import", imp.summary+" under cmd/ is allowed", "cmd/x/x.go", strings.Replace(body, "package m", "package x", 1)),
			golangci("deny-import/test-"+imp.name, Finding, "deny-import test-file", "deny-import", imp.summary+" in a test file is denied too", "a.go", "package m\n", "a_test.go", body),
		)
	}
	out = append(out,
		golangci("deny-import/slog", Success, "deny-import", "deny-import", "log/slog is allowed: the log pattern ends with $", "a.go", "package m\n\nimport \"log/slog\"\n\nfunc F() { slog.Info(\"x\") }\n"),
		golangci("deny-import/log-syslog", Success, "deny-import", "deny-import", "log/syslog is allowed: the log pattern ends with $", "a.go", "package m\n\nimport \"log/syslog\"\n\nvar _ = syslog.LOG_INFO\n"),
		golangci("deny-import/two-files", Finding, "deny-import", "deny-import", "log in two files of one package", "a.go", "package m\n\nimport \"log\"\n\nfunc A() { log.Print() }\n", "b.go", "package m\n\nimport \"log\"\n\nfunc B() { log.Print() }\n"),
		golangci("deny-import/generated", Success, "deny-import generated", "deny-import", "log in a generated file is skipped", "a.go", "// Code generated by gen. DO NOT EDIT.\n\npackage m\n\nimport \"log\"\n\nfunc F() { log.Print() }\n"),
		dep("zap", Finding, "go.uber.org/zap is denied outside cmd/", "go.uber.org/zap", "", "a.go", "package m\n\nimport \"go.uber.org/zap\"\n\nfunc F() { zap.X() }\n"),
		dep("zapcore", Finding, "a subpackage of a denied prefix is denied", "go.uber.org/zap", "zapcore", "a.go", "package m\n\nimport \"go.uber.org/zap/zapcore\"\n\nfunc F() { zapcore.X() }\n"),
		dep("zap-cmd", Success, "go.uber.org/zap under cmd/ is allowed", "go.uber.org/zap", "", "cmd/x/x.go", "package x\n\nimport \"go.uber.org/zap\"\n\nfunc F() { zap.X() }\n"),
		dep("logrus", Finding, "logrus is denied", "github.com/sirupsen/logrus", "", "a.go", "package m\n\nimport \"github.com/sirupsen/logrus\"\n\nfunc F() { logrus.X() }\n"),
		dep("zerolog", Finding, "zerolog is denied", "github.com/rs/zerolog", "", "a.go", "package m\n\nimport \"github.com/rs/zerolog\"\n\nfunc F() { zerolog.X() }\n"),
		dep("zerolog-prefix-sibling", Finding, "a deny entry is a prefix, so a module that only shares a name prefix is denied too", "github.com/rs/zerologx", "", "a.go", "package m\n\nimport \"github.com/rs/zerologx\"\n\nfunc F() { zerologx.X() }\n"),
		dep("testify-mock-test", Finding, "testify/mock in a test file is denied", "github.com/stretchr/testify", "mock", "a.go", "package m\n", "a_test.go", "package m\n\nimport \"github.com/stretchr/testify/mock\"\n\nfunc f() { mock.X() }\n"),
		dep("testify-mock-source", Success, "testify/mock in a non-test file is allowed: no-mocks covers tests only", "github.com/stretchr/testify", "mock", "a.go", "package m\n\nimport \"github.com/stretchr/testify/mock\"\n\nfunc F() { mock.X() }\n"),
		dep("testify-assert-test", Success, "testify/assert in a test file is allowed", "github.com/stretchr/testify", "assert", "a.go", "package m\n", "a_test.go", "package m\n\nimport \"github.com/stretchr/testify/assert\"\n\nfunc f() { assert.X() }\n"),
		dep("gomock-test", Finding, "go.uber.org/mock in a test file is denied", "go.uber.org/mock", "gomock", "a.go", "package m\n", "a_test.go", "package m\n\nimport \"go.uber.org/mock/gomock\"\n\nfunc f() { gomock.X() }\n"),
		dep("golang-mock-xtest", Finding, "github.com/golang/mock in an external test package is denied", "github.com/golang/mock", "gomock", "a.go", "package m\n", "a_test.go", "package m_test\n\nimport \"github.com/golang/mock/gomock\"\n\nfunc f() { gomock.X() }\n"),
	)
	for _, cfg := range []struct{ name, vx, gc, src, category, summary string }{
		{"custom-list", "    lists:\n      - name: no-orm\n        files: sources\n        deny:\n          - {pkg: database/sql, message: use the repository port}\n",
			"        no-orm:\n          files: [\"$all\", \"!$test\"]\n          deny:\n            - pkg: database/sql\n              desc: use the repository port\n",
			"package m\n\nimport (\n\t\"database/sql\"\n\t\"log\"\n)\n\nvar _ = sql.ErrNoRows\n\nfunc F() { log.Print() }\n", Finding, "a configured list replaces both default lists"},
		{"custom-list-tests", "    lists:\n      - name: no-http\n        files: tests\n        deny:\n          - {pkg: net/http, message: use httptest}\n",
			"        no-http:\n          files: [\"$test\"]\n          deny:\n            - pkg: net/http\n              desc: use httptest\n",
			"package m\n\nimport \"net/http\"\n\nvar _ = http.MethodGet\n", Success, "a test-only list leaves a source file alone"},
	} {
		out = append(out, golangci("deny-import/config-"+cfg.name, cfg.category, "deny-import config", "deny-import", cfg.summary,
			"a.go", cfg.src,
			".vxlint.yml", "uniq-by-line: false\noptions:\n  deny-import:\n"+cfg.vx,
			".golangci.yml", "version: \"2\"\nlinters:\n  default: none\n  enable: [depguard]\n  settings:\n    depguard:\n      rules:\n"+cfg.gc+"issues:\n  uniq-by-line: false\n"))
	}
	return out
}

func last(path string) string { return path[strings.LastIndex(path, "/")+1:] }

func nolintScenarios() []gen {
	type target struct{ rule, linter, decl, line string }
	targets := []target{
		{"no-init", "gochecknoinits", "func init() {}", ""},
		{"forbid-call", "forbidigo", "func F() {", "\tfmt.Println()"},
		{"deny-import", "depguard", "", "import \"log\""},
	}
	forms := []struct {
		name, directive, category, summary string
		above                              bool
	}{
		{"bare", "//nolint", Success, "a bare //nolint suppresses every linter", false},
		{"all", "//nolint:all", Success, "//nolint:all suppresses every linter", false},
		{"named", "//nolint:%[1]s", Success, "//nolint naming the linter suppresses it", false},
		{"named-reason", "//nolint:%[1]s // kept for the plugin API", Success, "a named //nolint with an explanation", false},
		{"other", "//nolint:errcheck", Finding, "//nolint naming another linter suppresses nothing here", false},
		{"list", "//nolint:errcheck,%[1]s", Success, "//nolint with a list that includes the linter", false},
		{"list-spaces", "//nolint:errcheck, %[1]s", Success, "//nolint with a space after the comma", false},
		{"leading-space", "// nolint:%[1]s", Success, "a directive with a space after // still counts", false},
		{"upper", "//NOLINT:%[1]s", Finding, "an upper-case directive is a plain comment", false},
		{"line-above", "//nolint:%[1]s", Finding, "a //nolint on its own line above a statement covers only that line", true},
	}
	var out []gen
	for _, t := range targets {
		for _, f := range forms {
			dir := f.directive
			if strings.Contains(dir, "%") {
				dir = fmt.Sprintf(dir, t.linter, t.rule)
			}
			var src string
			switch t.rule {
			case "no-init":
				if f.above {
					src = "package m\n\nvar x = 1\n\n" + dir + "\nvar _ = x\n\nfunc init() {}\n"
				} else {
					src = "package m\n\nfunc init() {} " + dir + "\n"
				}
			case "forbid-call":
				if f.above {
					src = "package m\n\nimport \"fmt\"\n\nfunc F() {\n\t" + dir + "\n\t_ = 1\n\tfmt.Println()\n}\n"
				} else {
					src = "package m\n\nimport \"fmt\"\n\nfunc F() {\n\tfmt.Println() " + dir + "\n}\n"
				}
			case "deny-import":
				if f.above {
					src = "package m\n\n" + dir + "\nimport \"strings\"\n\nimport \"log\"\n\nfunc F() { log.Print(strings.ToUpper(\"\")) }\n"
				} else {
					src = "package m\n\nimport \"log\" " + dir + "\n\nfunc F() { log.Print() }\n"
				}
			}
			out = append(out, golangci("nolint/"+t.rule+"-"+f.name, f.category, "nolint "+t.rule, t.rule, f.summary+" ("+t.rule+")", "a.go", src))
		}
		g := golangci("nolint/"+t.rule+"-rule-name", Edge, "nolint "+t.rule, t.rule, "vxlint also accepts its own rule name in a //nolint, golangci-lint does not know it ("+t.rule+")",
			"a.go", strings.Replace(out[len(out)-len(forms)+2].files[3], t.linter, t.rule, 1))
		g.diverge, g.class = "golangci-lint=rule-name-directive", "vxlint=clean golangci-lint=findings"
		out = append(out, g)
	}
	out = append(out,
		golangci("nolint/decl-above-func", Success, "nolint forbid-call", "forbid-call", "a //nolint above a function covers its whole body", "a.go", "package m\n\nimport \"fmt\"\n\n//nolint:forbidigo\nfunc F() {\n\tfmt.Println()\n\tfmt.Println()\n}\n"),
		golangci("nolint/decl-above-init", Success, "nolint no-init", "no-init", "a //nolint above func init covers it", "a.go", "package m\n\n//nolint:gochecknoinits\nfunc init() {}\n"),
		golangci("nolint/package-clause", Success, "nolint no-init", "no-init", "a //nolint above the package clause covers the whole file", "a.go", "//nolint:gochecknoinits\npackage m\n\nfunc init() {}\n\nfunc init() {}\n"),
		golangci("nolint/import-group", Success, "nolint deny-import", "deny-import", "a //nolint above an import group covers the group", "a.go", "package m\n\n//nolint:depguard\nimport (\n\t\"log\"\n)\n\nfunc F() { log.Print() }\n"),
		golangci("nolint/one-of-two", Finding, "nolint forbid-call", "forbid-call", "a //nolint on one call leaves the other reported", "a.go", "package m\n\nimport \"fmt\"\n\nfunc F() {\n\tfmt.Println() //nolint:forbidigo\n\tfmt.Println()\n}\n"),
		golangci("nolint/block-comment", Finding, "nolint no-init", "no-init", "a /*nolint*/ block comment is not a directive", "a.go", "package m\n\nfunc init() {} /*nolint:gochecknoinits*/\n"),
		golangci("nolint/closing-brace", Finding, "nolint no-init", "no-init", "a //nolint after the closing brace of a multi-line init does not cover it", "a.go", "package m\n\nfunc init() {\n} //nolint:gochecknoinits\n"),
		golangci("nolint/opening-brace", Success, "nolint no-init", "no-init", "a //nolint after the opening brace of a multi-line init covers it", "a.go", "package m\n\nfunc init() { //nolint:gochecknoinits\n}\n"),
		golangci("nolint/doc-comment-line", Success, "nolint no-init", "no-init", "a //nolint as the last line of a doc comment covers the declaration", "a.go", "package m\n\n// init does nothing.\n//nolint:gochecknoinits\nfunc init() {}\n"),
	)
	for _, u := range []struct{ name, src, summary, rules string }{
		{"no-init", "package m\n\nvar x = 1 //nolint:gochecknoinits\n", "an unused //nolint:gochecknoinits", "no-init nolint-unused"},
		{"forbid-call", "package m\n\nfunc F() {} //nolint:forbidigo\n", "an unused //nolint:forbidigo", "forbid-call nolint-unused"},
		{"deny-import", "package m\n\nimport \"strings\" //nolint:depguard\n\nvar _ = strings.ToUpper\n", "an unused //nolint:depguard", "deny-import nolint-unused"},
		{"reason", "package m\n\nvar x = 1 //nolint:gochecknoinits // legacy\n", "an unused //nolint with an explanation", "no-init nolint-unused"},
		{"two-unused", "package m\n\nfunc F() {} //nolint:gochecknoinits,forbidigo\n", "a //nolint with two unused linters", "no-init forbid-call nolint-unused"},
		{"one-used", "package m\n\nfunc init() {} //nolint:gochecknoinits,forbidigo\n", "a //nolint where one linter is used and one is not", "no-init forbid-call nolint-unused"},
		{"above-decl", "package m\n\n//nolint:gochecknoinits\nfunc F() {}\n", "an unused //nolint above a declaration", "no-init nolint-unused"},
		{"twice", "package m\n\nvar a = 1 //nolint:gochecknoinits\n\nvar b = 2 //nolint:gochecknoinits\n", "two unused directives", "no-init nolint-unused"},
	} {
		g := golangci("nolint-unused/"+u.name, Finding, "nolint nolint-unused", u.rules, u.summary+" is reported", "a.go", u.src)
		if u.name == "two-unused" {
			g.files = append(g.files, ".vxlint.yml", "rules:\n  nolint-unused: error\nuniq-by-line: false\n", ".golangci.yml", GolangciConfig(strings.Fields(u.rules))+"  uniq-by-line: false\n")
		}
		out = append(out, g)
	}
	out = append(out,
		golangci("nolint-unused/used", Success, "nolint nolint-unused", "no-init nolint-unused", "a //nolint that suppresses a finding is not reported", "a.go", "package m\n\nfunc init() {} //nolint:gochecknoinits\n"),
		golangci("nolint-unused/disabled-linter", Success, "nolint nolint-unused", "no-init nolint-unused", "a //nolint for a linter that is not enabled is not reported", "a.go", "package m\n\nvar x = 1 //nolint:errcheck\n"),
	)
	return out
}

func lintEdgeScenarios() []gen {
	out := []gen{
		golangci("generated/header-top", Success, "generated no-init", "no-init", "the standard generated header at the top", "a.go", "// Code generated by protoc-gen-go. DO NOT EDIT.\n\npackage m\n\nfunc init() {}\n"),
		golangci("generated/header-after-package", Finding, "generated no-init", "no-init", "a generated header after the package clause does not mark the file", "a.go", "package m\n\n// Code generated by stringer. DO NOT EDIT.\n\nfunc init() {}\n"),
		golangci("generated/header-wrong-case", Finding, "generated no-init", "no-init", "a header with the wrong case does not mark the file", "a.go", "// code generated by hand. do not edit.\n\npackage m\n\nfunc init() {}\n"),
		golangci("generated/header-no-period", Finding, "generated no-init", "no-init", "a header without the final period does not mark the file", "a.go", "// Code generated by gen. DO NOT EDIT\n\npackage m\n\nfunc init() {}\n"),
		golangci("generated/header-block", Finding, "generated no-init", "no-init", "a generated header in a block comment does not mark the file", "a.go", "/* Code generated by gen. DO NOT EDIT. */\n\npackage m\n\nfunc init() {}\n"),
		golangci("generated/other-file", Finding, "generated no-init", "no-init", "a generated file does not hide the findings of its sibling", "a.go", "// Code generated by gen. DO NOT EDIT.\n\npackage m\n\nfunc init() {}\n", "b.go", "package m\n\nfunc init() {}\n"),
		golangci("generated/after-doc", Success, "generated no-init", "no-init", "a generated header after a doc comment", "a.go", "// Package m is generated.\n\n// Code generated by gen. DO NOT EDIT.\n\npackage m\n\nfunc init() {}\n"),
		golangci("build/ignore-tag", Success, "build-tags no-init", "no-init", "a file under //go:build ignore is not built", "a.go", "package m\n", "b.go", "//go:build ignore\n\npackage m\n\nfunc init() {}\n"),
		golangci("build/linux-tag", Finding, "build-tags no-init", "no-init", "a file under //go:build linux is built on linux", "a.go", "package m\n", "b.go", "//go:build linux\n\npackage m\n\nfunc init() {}\n"),
		golangci("build/windows-suffix", Success, "build-tags no-init", "no-init", "a _windows.go file is not built on linux", "a.go", "package m\n", "b_windows.go", "package m\n\nfunc init() {}\n"),
		golangci("build/plus-build", Success, "build-tags no-init", "no-init", "a legacy // +build line excludes the file", "a.go", "package m\n", "b.go", "// +build ignore\n\npackage m\n\nfunc init() {}\n"),
		golangci("build/negated", Success, "build-tags no-init", "no-init", "//go:build !linux is not built on linux", "a.go", "package m\n", "b.go", "//go:build !linux\n\npackage m\n\nfunc init() {}\n"),
		golangci("build/expression", Finding, "build-tags no-init", "no-init", "a compound build expression that holds", "a.go", "package m\n", "b.go", "//go:build (linux || darwin) && !ignore\n\npackage m\n\nfunc init() {}\n"),
		withEnv(golangci("build/custom-tag-off", Success, "build-tags no-init", "no-init", "a custom tag that is not set", "a.go", "package m\n", "b.go", "//go:build integration\n\npackage m\n\nfunc init() {}\n"), ""),
		withEnv(golangci("build/custom-tag-on", Finding, "build-tags no-init", "no-init", "a custom tag set through GOFLAGS", "a.go", "package m\n", "b.go", "//go:build integration\n\npackage m\n\nfunc init() {}\n"), "GOFLAGS=-tags=integration"),
		withEnv(golangci("build/goos-windows", Finding, "build-tags goos no-init", "no-init", "GOOS=windows builds the _windows.go file", "a.go", "package m\n", "b_windows.go", "package m\n\nfunc init() {}\n"), "GOOS=windows"),
		withEnv(golangci("build/goos-windows-linux-file", Success, "build-tags goos no-init", "no-init", "GOOS=windows drops the _linux.go file", "a.go", "package m\n", "b_linux.go", "package m\n\nfunc init() {}\n"), "GOOS=windows"),
		withEnv(golangci("build/goarch-arm64", Finding, "build-tags goarch no-init", "no-init", "GOARCH=arm64 builds the _arm64.go file", "a.go", "package m\n", "b_arm64.go", "package m\n\nfunc init() {}\n"), "GOARCH=arm64"),
		golangci("build/test-suffix-goos", Success, "build-tags test-file no-init", "no-init", "a _windows_test.go file is not built on linux", "a.go", "package m\n", "a_windows_test.go", "package m\n\nfunc init() {}\n"),
		golangci("cgo/init", Finding, "cgo no-init", "no-init", "init in a cgo file", "a.go", "package m\n\n// #include <stdlib.h>\nimport \"C\"\n\nfunc init() { C.free(nil) }\n"),
		golangci("cgo/preamble-comment", Success, "cgo no-init", "no-init", "a cgo preamble that mentions init", "a.go", "package m\n\n// static void init(void) {}\nimport \"C\"\n\n// F calls into C.\nfunc F() { C.init() }\n"),
		withEnv(golangci("cgo/disabled", Success, "cgo no-init", "no-init", "with CGO_ENABLED=0 a cgo file is not built", "a.go", "package m\n", "b.go", "package m\n\nimport \"C\"\n\nfunc init() {}\n"), "CGO_ENABLED=0"),
		golangci("cgo/forbid-call", Finding, "cgo forbid-call", "forbid-call", "fmt.Println in a cgo file", "a.go", "package m\n\n// #include <stdlib.h>\nimport \"C\"\n\nimport \"fmt\"\n\nfunc F() { C.free(nil); fmt.Println() }\n"),
	}
	for _, e := range []struct{ name, src, summary string }{
		{"unbalanced-params", "package m\n\nfunc X( {\n", "an unbalanced parameter list"},
		{"missing-package", "func X() {}\n", "a file without a package clause"},
		{"bad-import", "package m\n\nimport fmt\n", "an import path that is not a string"},
		{"stray-brace", "package m\n\n}\n", "a stray closing brace at top level"},
		{"bad-type", "package m\n\ntype T struct {\n", "an unterminated struct type"},
		{"unterminated-string", "package m\n\nvar s = \"x\n", "an unterminated string literal"},
		{"decl-after-body", "package m\n\nfunc init() {}\n\nimport \"fmt\"\n", "an import after a declaration"},
	} {
		g := golangci("syntax/"+e.name, Finding, "syntax", "no-init", e.summary+" is a typecheck finding on both", "a.go", e.src)
		out = append(out, g)
	}
	body := golangci("syntax/body", Finding, "syntax", "no-init", "a syntax error inside a function body no rule reads is a typecheck finding on both", "a.go", "package m\n\nfunc F() { x := }\n")
	full := golangci("syntax/body-full-parse", Finding, "syntax", "no-init", "a syntax error inside a function body with -full-parse", "a.go", "package m\n\nfunc F() { x := }\n")
	full.args = "-full-parse"
	out = append(out, body, full)
	for _, c := range []struct{ name, vx, gc, summary, vxSays, gcSays string }{
		{"bad-yaml", "rules: [\n", "version: \"2\"\nlinters: [\n", "a configuration file that is not YAML", "did not find expected node content", "did not find expected node content"},
		{"bad-regexp", "options:\n  forbid-call:\n    patterns:\n      - match: '(['\n", "version: \"2\"\nlinters:\n  default: none\n  enable: [forbidigo]\n  settings:\n    forbidigo:\n      forbid:\n        - pattern: '(['\n", "a forbid pattern that does not compile",
			"error parsing regexp: missing closing ]", "error parsing regexp: missing closing ]"},
		{"bad-level", "rules:\n  no-init: loud\n", "version: \"2\"\nlinters:\n  default: loud\n", "an unknown level", "level must be off, warn or error", "unknown group: loud"},
		{"unknown-rule", "rules:\n  no-such-rule: error\n", "version: \"2\"\nlinters:\n  default: none\n  enable: [no-such-linter]\n", "an unknown rule or linter", "unknown rule \"no-such-rule\"", "unknown linters: 'no-such-linter'"},
		{"wrong-type", "rules: 3\n", "version: \"2\"\nlinters: 3\n", "a key of the wrong type", "expected a mapping", "expected a map, got 'int'"},
	} {
		g := golangci("config/"+c.name, Failure, "config", "", c.summary+" is an error", "a.go", "package m\n\nfunc init() {}\n", ".vxlint.yml", c.vx, ".golangci.yml", c.gc)
		g.expect = []string{"vxlint: " + c.vxSays, "golangci-lint: " + c.gcSays}
		out = append(out, g)
	}
	timeoutMsg := "Timeout exceeded: try increasing it by passing --timeout option"
	timeoutBase := "version: \"2\"\nlinters:\n  default: none\n  enable: [gochecknoinits]\n"
	timeoutSrc := "package m\n\nfunc init() {}\n"
	for _, c := range []struct{ name, cfg, args, summary string }{
		{"run-timeout", timeoutBase + "run:\n  timeout: 1ms\n", "", "run.timeout of 1ms: exit 4, nothing on stdout, the timeout message on stderr"},
		{"run-timeout-flag", timeoutBase, "-timeout=1ms", "-timeout 1ms on the command line"},
		{"run-timeout-flag-beats-config", timeoutBase + "run:\n  timeout: 10m\n", "-timeout=1ms", "-timeout 1ms beats a run.timeout of ten minutes"},
	} {
		g := golangci("exit/"+c.name, Failure, "exit read-through", "", c.summary, "a.go", timeoutSrc, ".golangci.yml", c.cfg)
		g.args = c.args
		g.expect = []string{"vxlint: " + timeoutMsg, "golangci-lint: " + timeoutMsg}
		out = append(out, g)
	}
	out = append(out, golangci("exit/run-timeout-generous", Finding, "exit read-through", "", "run.timeout of ten minutes does not stop the run", "a.go", timeoutSrc, ".golangci.yml", timeoutBase+"run:\n  timeout: 10m\n"))
	uniqConfig := "version: \"2\"\nlinters:\n  default: none\n  enable: [gochecknoinits, forbidigo]\n  settings:\n    forbidigo:\n      forbid:\n        - pattern: '^fmt\\.Print.*$'\n          msg: write through an injected writer or logger\n"
	uniqSrc := "package m\n\nimport \"fmt\"\n\nfunc init() { fmt.Println() }\n"
	uniq := golangci("exit/uniq-by-line-default", Finding, "exit", "no-init forbid-call", "one finding per line by default on both sides: the forbid-call one", "a.go", uniqSrc, ".golangci.yml", uniqConfig)
	uniqOff := golangci("exit/uniq-by-line-off", Finding, "exit", "no-init forbid-call", "uniq-by-line: false reports both findings of the line on both sides", "a.go", uniqSrc,
		".vxlint.yml", "uniq-by-line: false\n", ".golangci.yml", uniqConfig+"issues:\n  uniq-by-line: false\n")
	out = append(out, uniq, uniqOff,
		golangci("exit/clean", Success, "exit", "no-init deny-import forbid-call", "a package with nothing to report exits 0", "a.go", "package m\n\n// F is clean.\nfunc F() int { return 1 }\n"),
		golangci("exit/all-rules", Finding, "exit", "no-init deny-import forbid-call", "three rules report at once", "a.go", "package m\n\nimport (\n\t\"fmt\"\n\t\"log\"\n)\n\nfunc init() { fmt.Println(); log.Print() }\n"),
		golangci("exit/findings-and-clean-package", Finding, "exit", "no-init", "one package with a finding and one without", "a.go", "package m\n\nfunc init() {}\n", "b/b.go", "package b\n\n// F is clean.\nfunc F() {}\n"),
	)
	return out
}

func withEnv(g gen, env string) gen {
	g.env = env
	return g
}

func unappliedKeyScenarios() []gen {
	src := "package m\n\nfunc init() {}\n"
	var out []gen
	for _, c := range []struct{ name, key, body, summary string }{
		{"run-timeout", "run", "  timeout: 5m\n", "a five-minute run.timeout preserves the finding with no warning from vxlint"},
		{"run-timeout-0s", "run", "  timeout: 0s\n", "a zero run.timeout disables the limit with no warning from vxlint"},
	} {
		g := golangci("unapplied/"+c.name, Finding, "config unapplied read-through", "", c.summary, "a.go", src,
			".golangci.yml", "version: \"2\"\n"+c.key+":\n"+c.body+"linters:\n  default: none\n  enable: [gochecknoinits]\n")
		g.expect = []string{"vxlint:"}
		out = append(out, g)
	}
	return out
}

func typecheckCgoScenarios() []gen {
	g := golangci("typecheck/cgo-missing-header-imports", Finding, "typecheck cgo", "",
		"a package importing a dependency whose cgo header is missing, and a package of that dependency that imports it: both imports are typecheck findings on both",
		".golangci.yml", "version: \"2\"\nlinters:\n  default: none\n  enable: [govet]\n",
		"go.mod", "module example.com/m\n\ngo 1.24\n\nrequire example.com/tf v0.0.0\n\nreplace example.com/tf => ./tf\n",
		"img/img.go", "package img\n\nimport (\n\ttf \"example.com/tf\"\n\t\"example.com/tf/op\"\n)\n\n// Run builds a tensor.\nfunc Run() int {\n\ttensor, _ := tf.NewTensor(1)\n\n\treturn op.Const(tensor)\n}\n",
		"tf/go.mod", "module example.com/tf\n\ngo 1.24\n",
		"tf/tf.go", "package tf\n\n// #include \"tensorflow/c/c_api.h\"\nimport \"C\"\n\n// DataType is a tensor type.\ntype DataType C.TF_DataType\n\n// NewTensor makes a tensor.\nfunc NewTensor(v any) (int, error) { return 0, nil }\n",
		"tf/op/op.go", "package op\n\nimport tf \"example.com/tf\"\n\n// Const makes a constant.\nfunc Const(v any) int {\n\tn, _ := tf.NewTensor(v)\n\n\treturn n\n}\n")
	g.files = g.files[2:]
	g.args = "-rules none -typed govet"
	return []gen{g}
}
