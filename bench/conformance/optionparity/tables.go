package optionparity

var tagNames = []string{"json", "yaml", "xml", "toml", "bson", "avro", "mapstructure", "header", "envconfig", "env", "db"}

func pairDisabled(check string) [2]map[string]any {
	return [2]map[string]any{
		{"default": "none", "enable": []any{check}},
		{"default": "none", "enable": []any{check}, "disable": []any{check}},
	}
}

// Probes are the probe tables of the linters the recorder covers: every linter of the inventory that has settings.
var Probes = map[string]Table{
	"wrapcheck": {
		Values: map[string][]any{
			"extra-ignore-sigs[]":        {".Marshal(", ".Open("},
			"ignore-sigs[]":              {".Marshal(", ".Open("},
			"ignore-sig-regexps[]":       {`\.Marshal\(`, `\.Open\(`},
			"ignore-package-globs[]":     {"encoding/*", "os"},
			"ignore-interface-regexps[]": {"^I$", ".*"},
		},
	},
	"wsl_v5": {
		Repo: []string{"lint/typed/native/wslv5/testdata/src"},
		Context: map[string]map[string]any{
			"enable":  {"default": "none"},
			"disable": {"default": "all"},
		},
		Pairs: map[string][2]map[string]any{
			"enable[]=assign-exclusive": {{"default": "none", "enable": []any{"assign"}}, {"default": "none", "enable": []any{"assign", "assign-exclusive"}}},
			"enable[]=assign-expr":      {{"default": "none", "enable": []any{"assign"}}, {"default": "none", "enable": []any{"assign", "assign-expr"}}},
			"enable[]=cuddle-group":     {{"default": "none", "enable": []any{"if"}}, {"default": "none", "enable": []any{"if", "cuddle-group"}}},
			"disable[]=after-go":        pairDisabled("after-go"),
			"disable[]=append":          pairDisabled("append"),
			"disable[]=decl":            pairDisabled("decl"),
			"disable[]=expr":            pairDisabled("expr"),
		},
		Values: map[string][]any{
			"branch-max-lines":      {1, 3, 5, 10},
			"case-max-lines":        {1, 2, 3, 5},
			"cuddle-max-statements": {0, 2, 3, 5},
		},
	},
	"exhaustruct_v5": {
		With: map[string]map[string]any{
			"enforce-patterns[]": {"explicit-mode": true},
		},
		Values: map[string][]any{
			"enforce-patterns[]":     {`.*\.ExhaustructCustom`, `.*\.ExhaustructCustom[\d]{1,2}`, ".*"},
			"ignore-patterns[]":      {`.*\.ExhaustructCustom`, `.*\.ExhaustructCustom[\d]{1,2}`, ".*"},
			"optional-patterns[]":    {`.*\.ExhaustructCustom`, `.*\.ExhaustructCustom[\d]{1,2}`, ".*"},
			"allow-empty-patterns[]": {`.*\.ExhaustructCustom`, `.*\.ExhaustructCustom[\d]{1,2}`, ".*"},
		},
	},
	"musttag": {
		Required: map[string]map[string]any{
			"functions[]": {"name": "example.com/m/x-enc.Encode", "tag": "enc", "arg-pos": 1},
		},
		Values: map[string][]any{
			"functions[].name":    {"example.com/m/x-enc.Encode"},
			"functions[].tag":     {"json", "xml"},
			"functions[].arg-pos": {0},
		},
		Pairs: map[string][2]map[string]any{
			"functions[].arg-pos": {
				{"functions": []any{map[string]any{"name": "example.com/m/x-enc.Encode", "tag": "enc", "arg-pos": 0}}},
				{"functions": []any{map[string]any{"name": "example.com/m/x-enc.Encode", "tag": "enc", "arg-pos": 1}}},
			},
		},
	},
	"gofumpt": {
		Values: map[string][]any{
			"module-path": {"encoding", "example.com/m", "github.com/golangci/golangci-lint"},
		},
	},
	"gci": {
		With: map[string]map[string]any{
			"custom-order": {"sections": []any{"standard", "prefix(example.com/m/x-orders/b)", "default"}},
			"no-lex-order": {"sections": []any{"standard", "prefix(example.com/m/x-orders/b)", "prefix(example.com/m/x-orders/a)", "default"}},
		},
		Pairs: map[string][2]map[string]any{
			"sections[]=standard": {{"sections": []any{"default", "prefix(example.com/m)"}}, {"sections": []any{"standard", "default", "prefix(example.com/m)"}}},
		},
		Values: map[string][]any{
			"sections[]": {"prefix(example.com/m)", "prefix(github.com)", "prefix(golang.org)"},
		},
		Cases: map[string]Case{
			"sections-one-standard":   {Unit: "tail", Settings: map[string]any{"sections": []any{"standard"}}, Native: true},
			"sections-one-prefix":     {Unit: "tail", Settings: map[string]any{"sections": []any{"prefix(example.com)"}}, Native: true},
			"sections-null-item":      {Unit: "sorted", Settings: map[string]any{"sections": []any{"default", nil}}},
			"sections-null-first":     {Unit: "sorted", Settings: map[string]any{"sections": []any{nil, "default"}}},
			"sections-scalar":         {Unit: "sorted", Settings: map[string]any{"sections": "default"}},
			"sections-scalar-list":    {Unit: "tail", Settings: map[string]any{"sections": "prefix(example.com),default"}},
			"sections-bool":           {Unit: "sorted", Settings: map[string]any{"sections": []any{true}}, Native: true},
			"standard-table":          {Unit: "simd", Settings: map[string]any{"sections": []any{"standard"}}},
			"standard-table-defaults": {Unit: "simd"},
		},
	},
	"gofmt": {
		Required: map[string]map[string]any{
			"rewrite-rules[]": {"pattern": "interface{}", "replacement": "any"},
		},
		Values: map[string][]any{
			"rewrite-rules[].pattern":     {"interface{}", "a[b:len(a)]"},
			"rewrite-rules[].replacement": {"any"},
		},
	},
	"exhaustive": {
		Values: map[string][]any{
			"check[]":             {"map", "switch"},
			"ignore-enum-members": {"West$", "Zero$", "."},
			"ignore-enum-types":   {"Direction", "."},
			"ignore-constants[]":  {"West$", "Zero$", "."},
			"ignore-types[]":      {"Direction", "."},
			"only-types[]":        {"Direction", "AccessControl", "."},
		},
	},
	"goconst": {
		With: map[string]map[string]any{
			"ignore-functions[]": {"ignore-calls": false},
			"min":                {"numbers": true},
			"max":                {"numbers": true},
		},
		Pairs: map[string][2]map[string]any{
			"exclude-types[]=Call": {{"ignore-calls": false, "exclude-types": []any{"Binary"}}, {"ignore-calls": false, "exclude-types": []any{"Binary", "Call"}}},
			"numbers":              {{"min-len": 1}, {"min-len": 1, "numbers": true}},
			"min":                  {{"min-len": 1, "numbers": true, "max": 10}, {"min-len": 1, "numbers": true, "max": 10, "min": 1}},
		},
		Cases: map[string]Case{
			"ignore-string-values-invalid-regex": {Unit: "calls", Settings: map[string]any{"ignore-calls": false, "ignore-string-values": []any{"[unclosed", "callvalue"}}, Native: true},
			"ignore-strings-invalid-regex":       {Unit: "calls", Settings: map[string]any{"ignore-calls": false, "ignore-strings": "[unclosed"}, Native: true},
		},
		Values: map[string][]any{
			"ignore-functions[]":     {"fmt.Println", "fmt.Print", "fmt.*"},
			"ignore-string-values[]": {"needconst", "^already", "value$", "[unclosed"},
			"ignore-strings":         {"needconst", "value$", "[unclosed"},
			"min":                    {1, 10, 2000},
			"max":                    {1, 10, 2000},
			"min-len":                {2, 10, 12},
			"min-occurrences":        {2, 4, 6},
		},
	},
	"golines": {
		Values: map[string][]any{
			"max-len": {40, 80},
			"tab-len": {1, 8},
		},
	},
	"grouper": {},
	"loggercheck": {
		Values: map[string][]any{
			"rules[]": {"(*example.com/m/x-custom.Logger).Debugw", "example.com/m/x-custom.Printw"},
		},
	},
	"misspell": {
		Required: map[string]map[string]any{
			"extra-words[]": {"typo": "iff", "correction": "if"},
		},
		Equivalent: map[string]string{
			"mode=default": "misspell.go of golangci-lint 2.15.0 switches on the mode: default falls to the branch an empty mode takes",
		},
		Values: map[string][]any{
			"extra-words[].typo":       {"iff", "cancelation"},
			"extra-words[].correction": {"if", "cancellation"},
			"ignore-rules[]":           {"lang" + "auge", "Dialogue", "success" + "full"},
		},
	},
	"modernize": {
		Repo: []string{"lint/typed/native/testdata/upstream/modernize/go1.27"},
	},
	"nolintlint": {
		With: map[string]map[string]any{
			"allow-no-explanation[]": {"require-explanation": true},
			"require-specific":       {"allow-unused": true},
		},
		Values: map[string][]any{
			"allow-no-explanation[]": {"lll", "gocritic"},
			"allow-unused":           {true},
		},
	},
	"nonamedreturns": {},
	"promlinter": {
		Values: map[string][]any{"strict": {true}},
	},
	"protogetter": {
		Generated: map[string]string{"skip-any-generated": "disable"},
		Cases: map[string]Case{
			"skip-any-generated-with-generated-disabled": {Unit: "anygen", Needs: []string{"pb"}, Settings: map[string]any{"skip-any-generated": true}, Extra: Extra{Generated: "disable"}},
		},
		Values: map[string][]any{
			"skip-files[]":        {"*_skip.go", "**/x-plain/*.go"},
			"skip-generated-by[]": {"my-gen"},
		},
	},
	"sloglint": {
		Required: map[string]map[string]any{
			"custom-funcs[]": {"name": "example.com/m/x-log.Info", "msg-pos": 0, "args-pos": 1},
		},
		Values: map[string][]any{
			"allowed-keys[]":          {"foo", "bar", "baz"},
			"forbidden-keys[]":        {"foo", "bar", "baz"},
			"custom-funcs[].name":     {"example.com/m/x-log.Info"},
			"custom-funcs[].msg-pos":  {0},
			"custom-funcs[].args-pos": {1},
		},
		Pairs: map[string][2]map[string]any{
			"custom-funcs[].msg-pos": {
				{"msg-style": "lowercased", "custom-funcs": []any{map[string]any{"name": "example.com/m/x-log.Info", "msg-pos": 0, "args-pos": 1}}},
				{"msg-style": "lowercased", "custom-funcs": []any{map[string]any{"name": "example.com/m/x-log.Info", "msg-pos": 1, "args-pos": 1}}},
			},
			"custom-funcs[].args-pos": {
				{"custom-funcs": []any{map[string]any{"name": "example.com/m/x-log.Info", "msg-pos": 0, "args-pos": 1}}},
				{"custom-funcs": []any{map[string]any{"name": "example.com/m/x-log.Info", "msg-pos": 0, "args-pos": 3}}},
			},
		},
	},
	"spancheck": {
		With: map[string]map[string]any{
			"ignore-check-signatures[]": {"checks": []any{"set-status"}},
		},
		Pairs: map[string][2]map[string]any{
			"checks[]=end": {{"checks": []any{"set-status"}}, {"checks": []any{"set-status", "end"}}},
		},
		Values: map[string][]any{
			"extra-start-span-signatures[]": {`\.begin:opentelemetry`},
			"ignore-check-signatures[]":     {"recordErr"},
		},
	},
	"testifylint": {
		Context: map[string]map[string]any{
			"enable":  {"disable-all": true},
			"disable": {"enable-all": true},
		},
		Pairs: map[string][2]map[string]any{
			"formatter.require-f-funcs": {
				{"disable-all": true, "enable": []any{"formatter"}},
				{"disable-all": true, "enable": []any{"formatter"}, "formatter": map[string]any{"require-f-funcs": true}},
			},
			"formatter.require-string-msg": {
				{"disable-all": true, "enable": []any{"formatter"}},
				{"disable-all": true, "enable": []any{"formatter"}, "formatter": map[string]any{"require-string-msg": true}},
			},
		},
		Values: map[string][]any{
			"expected-actual.pattern":  {"^result$", "^(res|want)$", "^want"},
			"require-error.fn-pattern": {"^NoError$", "^Error", "Is$"},
		},
	},
	"unparam": {},
	"unqueryvet": {
		Enable: map[string][]string{
			"check-sql-builders": {"errcheck"},
			"sql-builders":       {"errcheck"},
		},
		Cases: map[string]Case{
			"sql-builders-in-syntax-mode": {Unit: "squirrel", Needs: []string{"gorm", "sqlx", "pgx", "bun", "sqlboiler", "ent", "jet"}, Settings: map[string]any{"check-sql-builders": true}},
		},
		Required: map[string]map[string]any{
			"custom-rules[]": {"id": "star-rule", "pattern": "SELECT * FROM users", "action": "report", "message": "custom message"},
		},
		Pairs: map[string][2]map[string]any{
			"custom-rules[].patterns[]": {
				{"custom-rules": []any{map[string]any{"id": "star-rule", "pattern": "DELETE FROM", "action": "report", "message": "custom message"}}},
				{"custom-rules": []any{map[string]any{"id": "star-rule", "pattern": "DELETE FROM", "action": "report", "message": "custom message", "patterns": []any{"SELECT * FROM users"}}}},
			},
		},
		Values: map[string][]any{
			"allow[]":                {"SELECT \\* FROM", "SELECT *"},
			"allowed-patterns[]":     {"SELECT \\* FROM", ".*"},
			"custom-rules[].action":  {"allow", "ignore"},
			"custom-rules[].id":      {"other-rule"},
			"custom-rules[].message": {"another message"},
			"custom-rules[].pattern": {"DELETE FROM"},
			"custom-rules[].when":    {"isTest", "true"},
			"ignored-functions[]":    {"fmt.Sprintf", `d\.Query`},
		},
	},
	"unused": {
		With: map[string]map[string]any{"post-statements-are-reads": {"field-writes-are-uses": false}},
	},
	"varnamelen": {
		Values: map[string][]any{
			"ignore-decls[]":  {"ok bool", "i int", "t *testing.T"},
			"ignore-names[]":  {"fn", "i", "x"},
			"max-distance":    {1, 10},
			"min-name-length": {1, 2, 5},
		},
	},
	"tagliatelle": {
		Keys: map[string][]string{
			"case.rules.*":          tagNames,
			"case.extended-rules.*": tagNames,
			"case.extended-rules.*.initialism-overrides.*":             {"LHS", "RHS", "AWS", "ID", "URL"},
			"case.overrides[].rules.*":                                 tagNames,
			"case.overrides[].extended-rules.*":                        tagNames,
			"case.overrides[].extended-rules.*.initialism-overrides.*": {"LHS", "RHS", "AWS", "ID", "URL"},
		},
		Required: map[string]map[string]any{
			"case.extended-rules.*":             {"case": "camel"},
			"case.overrides[]":                  {"pkg": "$pkg"},
			"case.overrides[].extended-rules.*": {"case": "camel"},
		},
		With: map[string]map[string]any{
			"case.extended-rules.*.initialism-overrides.*":             {"extra-initialisms": true},
			"case.overrides[].extended-rules.*.initialism-overrides.*": {"extra-initialisms": true},
			"case.overrides[].pkg":                                     {"ignore": true},
		},
		Values: map[string][]any{
			"case.ignored-fields[]":             {"CommonServiceFooItem", "Name", "ID"},
			"case.overrides[].ignored-fields[]": {"CommonServiceFooItem", "Name", "ID"},
			"case.overrides[].pkg":              {"$pkg"},
		},
	},
	"goimports": {
		Values: map[string][]any{
			"local-prefixes[]": {"example.com/m", "github.com/golangci/golangci-lint", "golang.org"},
		},
	},
	"bodyclose": {},
	"canonicalheader": {
		Values: map[string][]any{
			"exclusions[]": {"XXX-XXX", "Test-HEader", "WWW-Authenticate"},
		},
	},
	"cyclop": {
		Values: map[string][]any{
			"max-complexity":  {1, 5, 15},
			"package-average": {0.5, 1, 3},
		},
	},
	"depguard": {
		Keys: map[string][]string{"rules.*": {"main"}},
		Required: map[string]map[string]any{
			"rules.*.deny[]": {"pkg": "log", "desc": "nope"},
		},
		With: map[string]map[string]any{
			"rules.*.files[]":   {"deny": []any{map[string]any{"pkg": "log", "desc": "nope"}}},
			"rules.*.allow[]":   {"deny": []any{map[string]any{"pkg": "log", "desc": "nope"}}},
			"rules.*.list-mode": {"allow": []any{"compress/gzip"}, "deny": []any{map[string]any{"pkg": "compress", "desc": "nope"}}},
		},
		Values: map[string][]any{
			"rules.*.allow[]":     {"log", "$gostd", "compress"},
			"rules.*.deny[].pkg":  {"log", "compress", "fmt"},
			"rules.*.deny[].desc": {"nope", "don't use it"},
			"rules.*.files[]":     {"$test", "!$test", "!**/*_ignore_file_rules.go", "$all"},
		},
	},
	"dogsled": {
		Values: map[string][]any{"max-blank-identifiers": {1, 3}},
	},
	"errcheck": {
		Values: map[string][]any{
			"exclude-functions[]": {"io/ioutil.ReadFile", "io/ioutil.ReadDir", "fmt.Println", "os.Remove"},
		},
	},
	"funlen": {
		Values: map[string][]any{
			"lines":      {5, 10, 20},
			"statements": {3, 5, 10},
		},
	},
	"gocognit": {
		Values: map[string][]any{"min-complexity": {1, 2, 5}},
	},
	"goheader": {
		Keys: map[string][]string{
			"values.const.*":  {"title"},
			"values.regexp.*": {"title"},
		},
		Context: map[string]map[string]any{
			"values": {"template": "MY {{title}}"},
		},
		Values: map[string][]any{
			"template":        {"MY TITLE.", "MY {{title}}"},
			"template-path":   {"_header.tmpl", "${base-path}/_header.tmpl"},
			"values.const.*":  {"TITLE."},
			"values.regexp.*": {`TITLE\.`, "T.*"},
		},
	},
	"gosmopolitan": {
		Values: map[string][]any{
			"escape-hatches[]":    {"fmt.Println", "example.com/m/x-hatch.Tr"},
			"watch-for-scripts[]": {"Hiragana", "Latin", "Katakana", "Han"},
		},
	},
	"lll": {
		Values: map[string][]any{
			"line-length": {40, 60, 80},
			"tab-width":   {4, 8},
		},
	},
	"maintidx": {
		Values: map[string][]any{"under": {50, 100}},
	},
	"makezero": {},
	"nlreturn": {
		Values: map[string][]any{"block-size": {2, 3}},
	},
	"rowserrcheck": {
		Values: map[string][]any{"packages[]": {"example.com/m/x-sqlx"}},
	},
	"testpackage": {
		Values: map[string][]any{
			"allow-packages[]": {"main", "testdata", "testpackage"},
			"skip-regexp":      {"testpackage_test.go", "_test.go"},
		},
	},
	"unconvert":      {},
	"usetesting":     {},
	"whitespace":     {},
	"interfacebloat": {Values: map[string][]any{"max": {1, 3}}},
	"thelper":        {},
}
