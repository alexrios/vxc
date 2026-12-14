package optionparity

import "github.com/versatile-sh/vxc/lint/typed"

var tagNames = []string{"json", "yaml", "xml", "toml", "bson", "avro", "mapstructure", "header", "envconfig", "env", "db"}

func pairDisabled(check string) [2]map[string]any {
	return [2]map[string]any{
		{"default": "none", "enable": []any{check}},
		{"default": "none", "enable": []any{check}, "disable": []any{check}},
	}
}

// Probes are the probe tables of the linters the recorder covers: every linter of the inventory that has settings.
var Probes = map[string]Table{
	"govet": {
		Context: map[string]map[string]any{
			"enable":  {"disable-all": true},
			"disable": {"enable-all": true},
		},
		Keys:   map[string][]string{"settings.*": {"printf"}},
		Values: map[string][]any{"settings.*": {map[string]any{"funcs": []any{"logf"}}}},
		Pairs: map[string][2]map[string]any{
			"disable[]=nilfunc":  {{}, {"disable": []any{"nilfunc"}}},
			"enable[]=findcall":  govetFindcallPair("enable", "disable-all"),
			"disable[]=findcall": govetFindcallPair("disable", "enable-all"),
		},
		Equivalent: map[string]string{
			"enable[]=asmdecl":       govetAssembly,
			"disable[]=asmdecl":      govetAssembly,
			"enable[]=framepointer":  govetAssembly,
			"disable[]=framepointer": govetAssembly,
			"enable[]=atomicalign":   govetAtomicAlign,
			"disable[]=atomicalign":  govetAtomicAlign,
		},
	},
	"staticcheck": {
		Pairs: staticcheckPairs(),
		Context: map[string]map[string]any{
			"dot-import-whitelist":       {"checks": []any{"ST1001"}},
			"http-status-code-whitelist": {"checks": []any{"ST1013"}},
			"initialisms":                {"checks": []any{"ST1003"}},
		},
		Values: map[string][]any{
			"checks[]":               {"SA100*"},
			"dot-import-whitelist[]": {"strings", "fmt"},
			"initialisms[]":          {"API", "URL"},
		},
	},
	"wsl": {
		Context: map[string]map[string]any{
			"error-variable-names": {"force-err-cuddling": true},
		},
		Values: map[string][]any{
			"allow-cuddle-with-calls[]":      {"before", "after"},
			"allow-cuddle-with-rhs[]":        {"after", "before"},
			"error-variable-names[]":         {"failure", "err"},
			"force-case-trailing-whitespace": {1},
		},
	},
	"nilnil": {Upstream: "nilnil"},
	"mnd": {
		Upstream: "mnd",
		Values: map[string][]any{
			"ignored-files[]":     {"mnd.go", ".*"},
			"ignored-functions[]": {"time.Sleep", "fmt.*", "os.*"},
			"ignored-numbers[]":   {"5", "0777", "1"},
		},
	},
	"bidichk": {Upstream: "bidichk"},
	"godot": {
		Upstream: "godot",
		Equivalent: map[string]string{
			"check-all": "GodotSettings of golangci-lint 2.15.0 has no check-all field: the key is dropped and only scope reaches godot",
		},
		Values: map[string][]any{
			"exclude[]": {"^ ", "Comment"},
		},
	},
	"errorlint": {
		Upstream: "errorlint",
		Pairs: map[string][2]map[string]any{
			"allowed-errors[].err":          errorlintPair("allowed-errors", "io.EOF", errorlintPkg+".ErrMagic", errorlintPkg+".Magic", errorlintPkg+".Magic"),
			"allowed-errors[].fun":          errorlintPair("allowed-errors", errorlintPkg+".ErrMagic", errorlintPkg+".ErrMagic", "other.Fun", errorlintPkg+".Magic"),
			"allowed-errors-wildcard[].err": errorlintPair("allowed-errors-wildcard", "io.E", errorlintPkg+".ErrM", errorlintPkg+".Magic", errorlintPkg+".Magic"),
			"allowed-errors-wildcard[].fun": errorlintPair("allowed-errors-wildcard", errorlintPkg+".Err", errorlintPkg+".Err", "other.", errorlintPkg+".Magic"),
		},
	},
	"iface": {
		Upstream: "iface",
		Equivalent: map[string]string{
			"enable[]=identical": "iface.go of golangci-lint 2.15.0 enables the identical analyzer alone when enable is empty",
		},
		Context: map[string]map[string]any{
			"settings": {"enable": []any{"unused", "unusedmethod"}},
		},
		Values: map[string][]any{
			"settings.unused.exclude[]":       {"example.com/m/up-iface_unused", "example.com/m/up-iface_all"},
			"settings.unusedmethod.exclude[]": {"example.com/m/up-iface_unusedmethod", "example.com/m/up-iface_all"},
		},
	},
	"gomodguard": {
		Pairs: map[string][2]map[string]any{
			"blocked.local-replace-directives": {{}, {"blocked": map[string]any{"local-replace-directives": true}}},
		},
		Keys: map[string][]string{"blocked.modules[].*": {"github.com/gofrs/uuid"}, "blocked.versions[].*": {"github.com/mitchellh/go-homedir"}},
		Required: map[string]map[string]any{
			"blocked.modules[].*":  {"recommendations": []any{"github.com/google/uuid"}},
			"blocked.versions[].*": {"version": "<=1.1.0"},
		},
		Values: map[string][]any{
			"allowed.domains[]":                     {"github.com"},
			"allowed.modules[]":                     {"github.com/gofrs/uuid"},
			"blocked.modules[].*.reason":            {"use google"},
			"blocked.modules[].*.recommendations[]": {"github.com/google/uuid"},
			"blocked.versions[].*.reason":           {"too old"},
			"blocked.versions[].*.version":          {"<=1.1.0"},
		},
	},
	"exhaustruct": {
		Upstream: "exhaustruct",
		Match:    "v4",
		Repo:     []string{"lint/typed/native/testdata/upstream/exhaustruct"},
		Values: map[string][]any{
			"allow-empty-rx[]": {".*", `.*\.AllowedStruct`, `.*\.ExhaustructCustom`},
			"exclude[]":        {`.*\.ExhaustructCustom`, ".*"},
			"include[]":        {`.*\.ExhaustructCustom`, ".*"},
		},
	},
	"forbidigo": {
		Upstream: "forbidigo",
		Pairs: map[string][2]map[string]any{
			"analyze-types": {
				{"forbid": []any{map[string]any{"pattern": `^fmt\.Print.*$`}}},
				{"forbid": []any{map[string]any{"pattern": `^fmt\.Print.*$`}}, "analyze-types": true},
			},
		},
		Required: map[string]map[string]any{
			"forbid[]": {"pattern": `fmt\.Print.*`},
		},
		Values: map[string][]any{
			"forbid[].msg":     {"no printing"},
			"forbid[].pattern": {`fmt\.Print.*`, "time.Sleep"},
			"forbid[].pkg":     {"^fmt$", "^time$"},
		},
	},
	"tagalign": {
		Upstream: "tagalign",
		Values: map[string][]any{
			"order[]": {"xml", "json", "yaml"},
		},
	},
	"importas": {
		Upstream: "importas",
		With: map[string]map[string]any{
			"no-unaliased":     {"alias": []any{map[string]any{"pkg": "fmt", "alias": "fff"}}},
			"no-extra-aliases": {"alias": []any{map[string]any{"pkg": "fmt", "alias": "fff"}}},
		},
		Required: map[string]map[string]any{
			"alias[]": {"pkg": "fmt", "alias": "fff"},
		},
		Values: map[string][]any{
			"alias[].alias": {"fff", "std_os"},
			"alias[].pkg":   {"fmt", "os"},
		},
	},
	"funcorder": {Upstream: "funcorder"},
	"dupword": {
		Upstream: "dupword",
		Values: map[string][]any{
			"ignore[]":   {"the", "and"},
			"keywords[]": {"the", "and"},
		},
	},
	"godoclint": {
		Upstream: "godoclint",
		Repo:     []string{"lint/typed/native/testdata/upstream/godoclint"},
		Context: map[string]map[string]any{
			"enable":  {"default": "none"},
			"disable": {"default": "all"},
			"options": {"default": "all"},
		},
		Values: map[string][]any{
			"options.max-len.length": {10, 40, 127},
		},
	},
	"perfsprint": {
		Upstream: "perfsprint",
		Repo:     []string{"lint/typed/native/testdata/upstream/perfsprint"},
	},
	"usestdlibvars": {
		Upstream: "usestdlibvars",
		Repo:     []string{"lint/typed/native/testdata/extra/usestdlibvars"},
	},
	"decorder": {
		Context: map[string]map[string]any{
			"disable-const-dec-num-check": {"disable-dec-num-check": false},
			"disable-type-dec-num-check":  {"disable-dec-num-check": false},
			"disable-var-dec-num-check":   {"disable-dec-num-check": false},
			"ignore-underscore-vars":      {"disable-dec-num-check": false},
		},
		Pairs: map[string][2]map[string]any{
			"dec-order[]=type":  {{"disable-dec-order-check": false}, {"disable-dec-order-check": false, "dec-order": []any{"const", "var", "func", "type"}}},
			"dec-order[]=const": {{"disable-dec-order-check": false}, {"disable-dec-order-check": false, "dec-order": []any{"type", "var", "func", "const"}}},
			"dec-order[]=var":   {{"disable-dec-order-check": false}, {"disable-dec-order-check": false, "dec-order": []any{"type", "const", "func", "var"}}},
			"dec-order[]=func":  {{"disable-dec-order-check": false}, {"disable-dec-order-check": false, "dec-order": []any{"func", "type", "const", "var"}}},
		},
		Values: map[string][]any{
			"disable-const-dec-num-check": {true},
			"disable-type-dec-num-check":  {true},
			"disable-var-dec-num-check":   {true},
			"ignore-underscore-vars":      {true},
		},
	},
	"ireturn": {
		Upstream: "ireturn",
		Repo:     []string{"lint/typed/native/testdata/upstream/ireturn"},
		Values: map[string][]any{
			"allow[]":  {"IreturnAllowDoer"},
			"reject[]": {"generic", "IreturnAllowDoer"},
		},
	},
	"gomoddirectives": {
		Values: map[string][]any{
			"go-version-pattern":           {`^1\.24`, `^1\.25`},
			"replace-allow-list[]":         {"example.com/a", "example.com/c"},
			"toolchain-pattern":            {`^go1\.2[0-5]`, `^go1\.27`},
			"check-module-path":            {true},
			"retract-allow-no-explanation": {true},
			"replace-local":                {true},
		},
	},
	"gomodguard_v2": {
		Enable: map[string][]string{"allowed[].match-type": {"godot"}},
		Required: map[string]map[string]any{
			"allowed[]": {"module": "github.com/ok/strict"},
			"blocked[]": {"module": "github.com/mod/versioned"},
		},
		Values: map[string][]any{
			"allowed[].module":            {"github.com/ok/exact"},
			"allowed[].version":           {"< 1.0.0", ">= 1.0.0"},
			"blocked[].module":            {"github.com/mod/blocked"},
			"blocked[].reason":            {"too old"},
			"blocked[].recommendations[]": {"github.com/mod/better"},
			"blocked[].version":           {"< 2.0.0", ">= 1.0.0"},
		},
		Pairs: map[string][2]map[string]any{
			"allowed[].match-type=prefix": {{"allowed": []any{map[string]any{"module": "github.com/ok/"}}}, {"allowed": []any{map[string]any{"module": "github.com/ok/", "match-type": "prefix"}}}},
			"allowed[].match-type=regex":  {{"allowed": []any{map[string]any{"module": "github.com/ok/.*"}}}, {"allowed": []any{map[string]any{"module": "github.com/ok/.*", "match-type": "regex"}}}},
			"blocked[].match-type":        {{"blocked": []any{map[string]any{"module": "github.com/mod/"}}}, {"blocked": []any{map[string]any{"module": "github.com/mod/", "match-type": "prefix"}}}},
		},
	},
	"predeclared": {
		Upstream: "predeclared",
		Repo:     []string{"lint/typed/native/testdata/upstream/predeclared"},
		Context: map[string]map[string]any{
			"qualified-name": {"mode": []any{"declare", "shadow"}},
		},
		Values: map[string][]any{"ignore[]": {"real", "recover", "len", "new"}, "mode[]": {"shadow", "declare"}},
	},
	"prealloc": {
		Upstream: "prealloc",
		Repo:     []string{"lint/typed/native/testdata/upstream/prealloc", "lint/typed/native/testdata/extra/prealloc"},
	},
	"paralleltest": {
		Upstream: "paralleltest",
		Repo:     []string{"lint/typed/native/testdata/upstream/paralleltest"},
	},
	"fatcontext": {
		Upstream: "fatcontext",
		Repo:     []string{"lint/typed/native/testdata/upstream/fatcontext"},
	},
	"recvcheck": {
		Upstream: "recvcheck",
		Repo:     []string{"lint/typed/native/testdata/extra/recvcheck"},
		Pairs: map[string][2]map[string]any{
			"disable-builtin": {{}, {"disable-builtin": true}},
		},
		Values: map[string][]any{"exclusions[]": {"Mixed.Get", "Mixed.Set", "*.Get", "Wild.Encode"}},
	},
	"gochecksumtype": {
		Upstream: "gochecksumtype",
		Repo:     []string{"lint/typed/native/testdata/upstream/gochecksumtype"},
	},
	"errchkjson": {
		Upstream: "errchkjson",
		Repo:     []string{"lint/typed/native/testdata/upstream/errchkjson", "lint/typed/native/testdata/extra/errchkjson"},
	},
	"embeddedstructfieldcheck": {
		Upstream: "embeddedstructfieldcheck",
		Repo:     []string{"lint/typed/native/testdata/upstream/embeddedstructfieldcheck"},
		Pairs: map[string][2]map[string]any{
			"empty-line": {{}, {"empty-line": false}},
		},
	},
	"asasalint": {
		Upstream: "asasalint",
		Repo:     []string{"lint/typed/native/testdata/extra/asasalint"},
		Values:   map[string][]any{"exclude[]": {`Append\(.*\)`, `\.Debugf`, `count`}},
	},
	"reassign": {
		Upstream: "reassign",
		Repo:     []string{"lint/typed/native/testdata/upstream/reassign"},
		Values:   map[string][]any{"patterns[]": {"DefaultClient", "DefaultTransport", ".*"}},
	},
	"nestif": {
		Upstream: "nestif",
		Repo:     []string{"lint/typed/native/testdata/upstream/nestif"},
		Values:   map[string][]any{"min-complexity": {1, 2, 10}},
	},
	"nakedret": {
		Upstream: "nakedret",
		Repo:     []string{"lint/typed/native/testdata/upstream/nakedret"},
		Values:   map[string][]any{"max-func-lines": {0, 1, 5, 100}},
	},
	"iotamixing": {
		Upstream: "iotamixing",
		Repo:     []string{"lint/typed/native/testdata/upstream/iotamixing"},
	},
	"ineffassign": {
		Upstream: "ineffassign",
		Repo:     []string{"lint/typed/native/testdata/upstream/ineffassign"},
	},
	"inamedparam": {
		Upstream: "inamedparam",
		Repo:     []string{"lint/typed/native/testdata/upstream/inamedparam"},
	},
	"godox": {
		Upstream: "godox",
		Repo:     []string{"lint/typed/native/testdata/extra/godox"},
		Values:   map[string][]any{"keywords[]": {"FIXME", "TODO", "BUG", "NOTE"}},
	},
	"gocyclo": {
		Upstream: "gocyclo",
		Repo:     []string{"lint/typed/native/testdata/upstream/gocyclo"},
		Values:   map[string][]any{"min-complexity": {1, 5, 20}},
	},
	"dupl": {
		Upstream: "dupl",
		Repo:     []string{"lint/typed/native/testdata/upstream/dupl", "lint/typed/native/testdata/extra/dupl"},
		Values:   map[string][]any{"threshold": {10, 20, 50, 100}},
	},
	"copyloopvar": {
		Upstream: "copyloopvar",
		Repo:     []string{"lint/typed/native/testdata/upstream/copyloopvar"},
	},
	"ginkgolinter": {},
	"gocritic": {
		Upstream: "gocritic",
		Repo:     []string{"lint/typed/native/testdata/upstream/gocritic/go1.22"},
		Pairs: map[string][2]map[string]any{
			"disable-all":                                {{"enabled-checks": []any{"hugeParam"}}, {"disable-all": true, "enabled-checks": []any{"hugeParam"}}},
			"disabled-checks[]=appendAssign":             {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"appendAssign"}}},
			"disabled-checks[]=appendCombine":            {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"appendCombine"}}},
			"disabled-checks[]=argOrder":                 {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"argOrder"}}},
			"disabled-checks[]=assignOp":                 {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"assignOp"}}},
			"disabled-checks[]=badCall":                  {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"badCall"}}},
			"disabled-checks[]=badCond":                  {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"badCond"}}},
			"disabled-checks[]=badLock":                  {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"badLock"}}},
			"disabled-checks[]=badRegexp":                {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"badRegexp"}}},
			"disabled-checks[]=badSorting":               {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"badSorting"}}},
			"disabled-checks[]=badSyncOnceFunc":          {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"badSyncOnceFunc"}}},
			"disabled-checks[]=boolExprSimplify":         {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"boolExprSimplify"}}},
			"disabled-checks[]=builtinShadow":            {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"builtinShadow"}}},
			"disabled-checks[]=builtinShadowDecl":        {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"builtinShadowDecl"}}},
			"disabled-checks[]=captLocal":                {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"captLocal"}}},
			"disabled-checks[]=caseOrder":                {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"caseOrder"}}},
			"disabled-checks[]=codegenComment":           {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"codegenComment"}}},
			"disabled-checks[]=commentFormatting":        {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"commentFormatting"}}},
			"disabled-checks[]=commentedOutCode":         {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"commentedOutCode"}}},
			"disabled-checks[]=commentedOutImport":       {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"commentedOutImport"}}},
			"disabled-checks[]=defaultCaseOrder":         {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"defaultCaseOrder"}}},
			"disabled-checks[]=deferInLoop":              {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"deferInLoop"}}},
			"disabled-checks[]=deferUnlambda":            {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"deferUnlambda"}}},
			"disabled-checks[]=deprecatedComment":        {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"deprecatedComment"}}},
			"disabled-checks[]=docStub":                  {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"docStub"}}},
			"disabled-checks[]=dupArg":                   {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"dupArg"}}},
			"disabled-checks[]=dupBranchBody":            {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"dupBranchBody"}}},
			"disabled-checks[]=dupCase":                  {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"dupCase"}}},
			"disabled-checks[]=dupImport":                {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"dupImport"}}},
			"disabled-checks[]=dupOption":                {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"dupOption"}}},
			"disabled-checks[]=dupSubExpr":               {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"dupSubExpr"}}},
			"disabled-checks[]=dynamicFmtString":         {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"dynamicFmtString"}}},
			"disabled-checks[]=elseif":                   {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"elseif"}}},
			"disabled-checks[]=emptyDecl":                {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"emptyDecl"}}},
			"disabled-checks[]=emptyFallthrough":         {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"emptyFallthrough"}}},
			"disabled-checks[]=emptyStringTest":          {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"emptyStringTest"}}},
			"disabled-checks[]=equalFold":                {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"equalFold"}}},
			"disabled-checks[]=evalOrder":                {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"evalOrder"}}},
			"disabled-checks[]=exitAfterDefer":           {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"exitAfterDefer"}}},
			"disabled-checks[]=exposedSyncMutex":         {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"exposedSyncMutex"}}},
			"disabled-checks[]=externalErrorReassign":    {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"externalErrorReassign"}}},
			"disabled-checks[]=filepathJoin":             {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"filepathJoin"}}},
			"disabled-checks[]=flagDeref":                {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"flagDeref"}}},
			"disabled-checks[]=flagName":                 {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"flagName"}}},
			"disabled-checks[]=hexLiteral":               {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"hexLiteral"}}},
			"disabled-checks[]=httpNoBody":               {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"httpNoBody"}}},
			"disabled-checks[]=hugeParam":                {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"hugeParam"}}},
			"disabled-checks[]=ifElseChain":              {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"ifElseChain"}}},
			"disabled-checks[]=importShadow":             {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"importShadow"}}},
			"disabled-checks[]=indexAlloc":               {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"indexAlloc"}}},
			"disabled-checks[]=initClause":               {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"initClause"}}},
			"disabled-checks[]=mapKey":                   {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"mapKey"}}},
			"disabled-checks[]=methodExprCall":           {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"methodExprCall"}}},
			"disabled-checks[]=nestingReduce":            {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"nestingReduce"}}},
			"disabled-checks[]=newDeref":                 {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"newDeref"}}},
			"disabled-checks[]=nilValReturn":             {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"nilValReturn"}}},
			"disabled-checks[]=octalLiteral":             {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"octalLiteral"}}},
			"disabled-checks[]=offBy1":                   {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"offBy1"}}},
			"disabled-checks[]=paramTypeCombine":         {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"paramTypeCombine"}}},
			"disabled-checks[]=preferDecodeRune":         {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"preferDecodeRune"}}},
			"disabled-checks[]=preferFilepathJoin":       {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"preferFilepathJoin"}}},
			"disabled-checks[]=preferFprint":             {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"preferFprint"}}},
			"disabled-checks[]=preferStringWriter":       {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"preferStringWriter"}}},
			"disabled-checks[]=preferWriteByte":          {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"preferWriteByte"}}},
			"disabled-checks[]=ptrToRefParam":            {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"ptrToRefParam"}}},
			"disabled-checks[]=rangeAppendAll":           {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"rangeAppendAll"}}},
			"disabled-checks[]=rangeExprCopy":            {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"rangeExprCopy"}}},
			"disabled-checks[]=rangeValCopy":             {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"rangeValCopy"}}},
			"disabled-checks[]=redundantSprint":          {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"redundantSprint"}}},
			"disabled-checks[]=regexpMust":               {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"regexpMust"}}},
			"disabled-checks[]=regexpPattern":            {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"regexpPattern"}}},
			"disabled-checks[]=regexpSimplify":           {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"regexpSimplify"}}},
			"disabled-checks[]=returnAfterHttpError":     {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"returnAfterHttpError"}}},
			"disabled-checks[]=singleCaseSwitch":         {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"singleCaseSwitch"}}},
			"disabled-checks[]=sliceClear":               {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"sliceClear"}}},
			"disabled-checks[]=sloppyLen":                {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"sloppyLen"}}},
			"disabled-checks[]=sloppyReassign":           {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"sloppyReassign"}}},
			"disabled-checks[]=sloppyTypeAssert":         {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"sloppyTypeAssert"}}},
			"disabled-checks[]=sortSlice":                {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"sortSlice"}}},
			"disabled-checks[]=sprintfQuotedString":      {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"sprintfQuotedString"}}},
			"disabled-checks[]=sqlQuery":                 {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"sqlQuery"}}},
			"disabled-checks[]=stringConcatSimplify":     {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"stringConcatSimplify"}}},
			"disabled-checks[]=stringXbytes":             {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"stringXbytes"}}},
			"disabled-checks[]=stringsCompare":           {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"stringsCompare"}}},
			"disabled-checks[]=switchTrue":               {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"switchTrue"}}},
			"disabled-checks[]=syncMapLoadAndDelete":     {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"syncMapLoadAndDelete"}}},
			"disabled-checks[]=timeExprSimplify":         {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"timeExprSimplify"}}},
			"disabled-checks[]=todoCommentWithoutDetail": {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"todoCommentWithoutDetail"}}},
			"disabled-checks[]=tooManyResultsChecker":    {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"tooManyResultsChecker"}}},
			"disabled-checks[]=truncateCmp":              {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"truncateCmp"}}},
			"disabled-checks[]=typeAssertChain":          {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"typeAssertChain"}}},
			"disabled-checks[]=typeDefFirst":             {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"typeDefFirst"}}},
			"disabled-checks[]=typeSwitchVar":            {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"typeSwitchVar"}}},
			"disabled-checks[]=typeUnparen":              {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"typeUnparen"}}},
			"disabled-checks[]=uncheckedInlineErr":       {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"uncheckedInlineErr"}}},
			"disabled-checks[]=underef":                  {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"underef"}}},
			"disabled-checks[]=unlabelStmt":              {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"unlabelStmt"}}},
			"disabled-checks[]=unlambda":                 {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"unlambda"}}},
			"disabled-checks[]=unnamedResult":            {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"unnamedResult"}}},
			"disabled-checks[]=unnecessaryBlock":         {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"unnecessaryBlock"}}},
			"disabled-checks[]=unnecessaryDefer":         {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"unnecessaryDefer"}}},
			"disabled-checks[]=unslice":                  {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"unslice"}}},
			"disabled-checks[]=valSwap":                  {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"valSwap"}}},
			"disabled-checks[]=weakCond":                 {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"weakCond"}}},
			"disabled-checks[]=whyNoLint":                {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"whyNoLint"}}},
			"disabled-checks[]=wrapperFunc":              {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"wrapperFunc"}}},
			"disabled-checks[]=yodaStyleExpr":            {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"yodaStyleExpr"}}},
			"disabled-checks[]=zeroByteRepeat":           {{"enable-all": true}, {"enable-all": true, "disabled-checks": []any{"zeroByteRepeat"}}},
			"disabled-tags[]=diagnostic":                 {{"enable-all": true}, {"enable-all": true, "disabled-tags": []any{"diagnostic"}}},
			"disabled-tags[]=style":                      {{"enable-all": true}, {"enable-all": true, "disabled-tags": []any{"style"}}},
			"disabled-tags[]=performance":                {{"enable-all": true}, {"enable-all": true, "disabled-tags": []any{"performance"}}},
			"disabled-tags[]=experimental":               {{"enable-all": true}, {"enable-all": true, "disabled-tags": []any{"experimental"}}},
			"disabled-tags[]=opinionated":                {{"enable-all": true}, {"enable-all": true, "disabled-tags": []any{"opinionated"}}},
			"disabled-tags[]=security":                   {{"enable-all": true}, {"enable-all": true, "disabled-tags": []any{"security"}}},
			"enable-all":                                 {{}, {"enable-all": true}},
			"enabled-checks[]=appendAssign":              {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"appendAssign"}}},
			"enabled-checks[]=appendCombine":             {{"disable-all": true, "enabled-tags": []any{"opinionated"}}, {"disable-all": true, "enabled-tags": []any{"opinionated"}, "enabled-checks": []any{"appendCombine"}}},
			"enabled-checks[]=argOrder":                  {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"argOrder"}}},
			"enabled-checks[]=assignOp":                  {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"assignOp"}}},
			"enabled-checks[]=badCall":                   {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"badCall"}}},
			"enabled-checks[]=badCond":                   {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"badCond"}}},
			"enabled-checks[]=badLock":                   {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"badLock"}}},
			"enabled-checks[]=badRegexp":                 {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"badRegexp"}}},
			"enabled-checks[]=badSorting":                {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"badSorting"}}},
			"enabled-checks[]=badSyncOnceFunc":           {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"badSyncOnceFunc"}}},
			"enabled-checks[]=boolExprSimplify":          {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"boolExprSimplify"}}},
			"enabled-checks[]=builtinShadow":             {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"builtinShadow"}}},
			"enabled-checks[]=builtinShadowDecl":         {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"builtinShadowDecl"}}},
			"enabled-checks[]=captLocal":                 {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"captLocal"}}},
			"enabled-checks[]=caseOrder":                 {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"caseOrder"}}},
			"enabled-checks[]=codegenComment":            {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"codegenComment"}}},
			"enabled-checks[]=commentFormatting":         {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"commentFormatting"}}},
			"enabled-checks[]=commentedOutCode":          {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"commentedOutCode"}}},
			"enabled-checks[]=commentedOutImport":        {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"commentedOutImport"}}},
			"enabled-checks[]=defaultCaseOrder":          {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"defaultCaseOrder"}}},
			"enabled-checks[]=deferInLoop":               {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"deferInLoop"}}},
			"enabled-checks[]=deferUnlambda":             {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"deferUnlambda"}}},
			"enabled-checks[]=deprecatedComment":         {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"deprecatedComment"}}},
			"enabled-checks[]=docStub":                   {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"docStub"}}},
			"enabled-checks[]=dupArg":                    {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"dupArg"}}},
			"enabled-checks[]=dupBranchBody":             {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"dupBranchBody"}}},
			"enabled-checks[]=dupCase":                   {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"dupCase"}}},
			"enabled-checks[]=dupImport":                 {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"dupImport"}}},
			"enabled-checks[]=dupOption":                 {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"dupOption"}}},
			"enabled-checks[]=dupSubExpr":                {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"dupSubExpr"}}},
			"enabled-checks[]=dynamicFmtString":          {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"dynamicFmtString"}}},
			"enabled-checks[]=elseif":                    {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"elseif"}}},
			"enabled-checks[]=emptyDecl":                 {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"emptyDecl"}}},
			"enabled-checks[]=emptyFallthrough":          {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"emptyFallthrough"}}},
			"enabled-checks[]=emptyStringTest":           {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"emptyStringTest"}}},
			"enabled-checks[]=equalFold":                 {{"disable-all": true, "enabled-tags": []any{"opinionated"}}, {"disable-all": true, "enabled-tags": []any{"opinionated"}, "enabled-checks": []any{"equalFold"}}},
			"enabled-checks[]=evalOrder":                 {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"evalOrder"}}},
			"enabled-checks[]=exitAfterDefer":            {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"exitAfterDefer"}}},
			"enabled-checks[]=exposedSyncMutex":          {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"exposedSyncMutex"}}},
			"enabled-checks[]=externalErrorReassign":     {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"externalErrorReassign"}}},
			"enabled-checks[]=filepathJoin":              {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"filepathJoin"}}},
			"enabled-checks[]=flagDeref":                 {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"flagDeref"}}},
			"enabled-checks[]=flagName":                  {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"flagName"}}},
			"enabled-checks[]=hexLiteral":                {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"hexLiteral"}}},
			"enabled-checks[]=httpNoBody":                {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"httpNoBody"}}},
			"enabled-checks[]=hugeParam":                 {{"disable-all": true, "enabled-tags": []any{"opinionated"}}, {"disable-all": true, "enabled-tags": []any{"opinionated"}, "enabled-checks": []any{"hugeParam"}}},
			"enabled-checks[]=ifElseChain":               {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"ifElseChain"}}},
			"enabled-checks[]=importShadow":              {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"importShadow"}}},
			"enabled-checks[]=indexAlloc":                {{"disable-all": true, "enabled-tags": []any{"opinionated"}}, {"disable-all": true, "enabled-tags": []any{"opinionated"}, "enabled-checks": []any{"indexAlloc"}}},
			"enabled-checks[]=initClause":                {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"initClause"}}},
			"enabled-checks[]=mapKey":                    {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"mapKey"}}},
			"enabled-checks[]=methodExprCall":            {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"methodExprCall"}}},
			"enabled-checks[]=nestingReduce":             {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"nestingReduce"}}},
			"enabled-checks[]=newDeref":                  {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"newDeref"}}},
			"enabled-checks[]=nilValReturn":              {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"nilValReturn"}}},
			"enabled-checks[]=octalLiteral":              {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"octalLiteral"}}},
			"enabled-checks[]=offBy1":                    {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"offBy1"}}},
			"enabled-checks[]=paramTypeCombine":          {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"paramTypeCombine"}}},
			"enabled-checks[]=preferDecodeRune":          {{"disable-all": true, "enabled-tags": []any{"opinionated"}}, {"disable-all": true, "enabled-tags": []any{"opinionated"}, "enabled-checks": []any{"preferDecodeRune"}}},
			"enabled-checks[]=preferFilepathJoin":        {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"preferFilepathJoin"}}},
			"enabled-checks[]=preferFprint":              {{"disable-all": true, "enabled-tags": []any{"opinionated"}}, {"disable-all": true, "enabled-tags": []any{"opinionated"}, "enabled-checks": []any{"preferFprint"}}},
			"enabled-checks[]=preferStringWriter":        {{"disable-all": true, "enabled-tags": []any{"opinionated"}}, {"disable-all": true, "enabled-tags": []any{"opinionated"}, "enabled-checks": []any{"preferStringWriter"}}},
			"enabled-checks[]=preferWriteByte":           {{"disable-all": true, "enabled-checks": []any{"hugeParam"}}, {"disable-all": true, "enabled-checks": []any{"hugeParam", "preferWriteByte"}}},
			"enabled-checks[]=ptrToRefParam":             {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"ptrToRefParam"}}},
			"enabled-checks[]=rangeAppendAll":            {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"rangeAppendAll"}}},
			"enabled-checks[]=rangeExprCopy":             {{"disable-all": true, "enabled-tags": []any{"opinionated"}}, {"disable-all": true, "enabled-tags": []any{"opinionated"}, "enabled-checks": []any{"rangeExprCopy"}}},
			"enabled-checks[]=rangeValCopy":              {{"disable-all": true, "enabled-tags": []any{"opinionated"}}, {"disable-all": true, "enabled-tags": []any{"opinionated"}, "enabled-checks": []any{"rangeValCopy"}}},
			"enabled-checks[]=redundantSprint":           {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"redundantSprint"}}},
			"enabled-checks[]=regexpMust":                {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"regexpMust"}}},
			"enabled-checks[]=regexpPattern":             {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"regexpPattern"}}},
			"enabled-checks[]=regexpSimplify":            {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"regexpSimplify"}}},
			"enabled-checks[]=returnAfterHttpError":      {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"returnAfterHttpError"}}},
			"enabled-checks[]=singleCaseSwitch":          {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"singleCaseSwitch"}}},
			"enabled-checks[]=sliceClear":                {{"disable-all": true, "enabled-tags": []any{"opinionated"}}, {"disable-all": true, "enabled-tags": []any{"opinionated"}, "enabled-checks": []any{"sliceClear"}}},
			"enabled-checks[]=sloppyLen":                 {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"sloppyLen"}}},
			"enabled-checks[]=sloppyReassign":            {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"sloppyReassign"}}},
			"enabled-checks[]=sloppyTypeAssert":          {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"sloppyTypeAssert"}}},
			"enabled-checks[]=sortSlice":                 {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"sortSlice"}}},
			"enabled-checks[]=sprintfQuotedString":       {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"sprintfQuotedString"}}},
			"enabled-checks[]=sqlQuery":                  {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"sqlQuery"}}},
			"enabled-checks[]=stringConcatSimplify":      {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"stringConcatSimplify"}}},
			"enabled-checks[]=stringXbytes":              {{"disable-all": true, "enabled-tags": []any{"opinionated"}}, {"disable-all": true, "enabled-tags": []any{"opinionated"}, "enabled-checks": []any{"stringXbytes"}}},
			"enabled-checks[]=stringsCompare":            {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"stringsCompare"}}},
			"enabled-checks[]=switchTrue":                {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"switchTrue"}}},
			"enabled-checks[]=syncMapLoadAndDelete":      {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"syncMapLoadAndDelete"}}},
			"enabled-checks[]=timeExprSimplify":          {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"timeExprSimplify"}}},
			"enabled-checks[]=todoCommentWithoutDetail":  {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"todoCommentWithoutDetail"}}},
			"enabled-checks[]=tooManyResultsChecker":     {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"tooManyResultsChecker"}}},
			"enabled-checks[]=truncateCmp":               {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"truncateCmp"}}},
			"enabled-checks[]=typeAssertChain":           {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"typeAssertChain"}}},
			"enabled-checks[]=typeDefFirst":              {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"typeDefFirst"}}},
			"enabled-checks[]=typeSwitchVar":             {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"typeSwitchVar"}}},
			"enabled-checks[]=typeUnparen":               {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"typeUnparen"}}},
			"enabled-checks[]=uncheckedInlineErr":        {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"uncheckedInlineErr"}}},
			"enabled-checks[]=underef":                   {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"underef"}}},
			"enabled-checks[]=unlabelStmt":               {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"unlabelStmt"}}},
			"enabled-checks[]=unlambda":                  {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"unlambda"}}},
			"enabled-checks[]=unnamedResult":             {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"unnamedResult"}}},
			"enabled-checks[]=unnecessaryBlock":          {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"unnecessaryBlock"}}},
			"enabled-checks[]=unnecessaryDefer":          {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"unnecessaryDefer"}}},
			"enabled-checks[]=unslice":                   {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"unslice"}}},
			"enabled-checks[]=valSwap":                   {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"valSwap"}}},
			"enabled-checks[]=weakCond":                  {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"weakCond"}}},
			"enabled-checks[]=whyNoLint":                 {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"whyNoLint"}}},
			"enabled-checks[]=wrapperFunc":               {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"wrapperFunc"}}},
			"enabled-checks[]=yodaStyleExpr":             {{"disable-all": true, "enabled-tags": []any{"performance"}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"yodaStyleExpr"}}},
			"enabled-checks[]=zeroByteRepeat":            {{"disable-all": true, "enabled-tags": []any{"opinionated"}}, {"disable-all": true, "enabled-tags": []any{"opinionated"}, "enabled-checks": []any{"zeroByteRepeat"}}},
			"enabled-tags[]=diagnostic":                  {{"disable-all": true, "enabled-checks": []any{"hugeParam"}}, {"disable-all": true, "enabled-checks": []any{"hugeParam"}, "enabled-tags": []any{"diagnostic"}}},
			"enabled-tags[]=style":                       {{"disable-all": true, "enabled-checks": []any{"hugeParam"}}, {"disable-all": true, "enabled-checks": []any{"hugeParam"}, "enabled-tags": []any{"style"}}},
			"enabled-tags[]=performance":                 {{"disable-all": true, "enabled-checks": []any{"appendAssign"}}, {"disable-all": true, "enabled-checks": []any{"appendAssign"}, "enabled-tags": []any{"performance"}}},
			"enabled-tags[]=experimental":                {{"disable-all": true, "enabled-checks": []any{"hugeParam"}}, {"disable-all": true, "enabled-checks": []any{"hugeParam"}, "enabled-tags": []any{"experimental"}}},
			"enabled-tags[]=opinionated":                 {{"disable-all": true, "enabled-checks": []any{"hugeParam"}}, {"disable-all": true, "enabled-checks": []any{"hugeParam"}, "enabled-tags": []any{"opinionated"}}},
			"enabled-tags[]=security":                    {{"disable-all": true, "enabled-checks": []any{"hugeParam"}}, {"disable-all": true, "enabled-checks": []any{"hugeParam"}, "enabled-tags": []any{"security"}}},
			"settings.captLocal.paramsOnly":              {{"disable-all": true, "enabled-checks": []any{"captLocal"}}, {"disable-all": true, "enabled-checks": []any{"captLocal"}, "settings": map[string]any{"captLocal": map[string]any{"paramsOnly": false}}}},
			"settings.commentedOutCode.minLength":        {{"disable-all": true, "enabled-checks": []any{"commentedOutCode"}}, {"disable-all": true, "enabled-checks": []any{"commentedOutCode"}, "settings": map[string]any{"commentedOutCode": map[string]any{"minLength": 1}}}},
			"settings.elseif.skipBalanced":               {{"disable-all": true, "enabled-checks": []any{"elseif"}}, {"disable-all": true, "enabled-checks": []any{"elseif"}, "settings": map[string]any{"elseif": map[string]any{"skipBalanced": false}}}},
			"settings.hugeParam.sizeThreshold":           {{"disable-all": true, "enabled-checks": []any{"hugeParam"}}, {"disable-all": true, "enabled-checks": []any{"hugeParam"}, "settings": map[string]any{"hugeParam": map[string]any{"sizeThreshold": 8}}}},
			"settings.ifElseChain.minThreshold":          {{"disable-all": true, "enabled-checks": []any{"ifElseChain"}}, {"disable-all": true, "enabled-checks": []any{"ifElseChain"}, "settings": map[string]any{"ifElseChain": map[string]any{"minThreshold": 1}}}},
			"settings.nestingReduce.bodyWidth":           {{"disable-all": true, "enabled-checks": []any{"nestingReduce"}}, {"disable-all": true, "enabled-checks": []any{"nestingReduce"}, "settings": map[string]any{"nestingReduce": map[string]any{"bodyWidth": 1}}}},
			"settings.rangeExprCopy.sizeThreshold":       {{"disable-all": true, "enabled-checks": []any{"rangeExprCopy"}}, {"disable-all": true, "enabled-checks": []any{"rangeExprCopy"}, "settings": map[string]any{"rangeExprCopy": map[string]any{"sizeThreshold": 8}}}},
			"settings.rangeExprCopy.skipTestFuncs":       {{"disable-all": true, "enabled-checks": []any{"rangeExprCopy"}}, {"disable-all": true, "enabled-checks": []any{"rangeExprCopy"}, "settings": map[string]any{"rangeExprCopy": map[string]any{"skipTestFuncs": false}}}},
			"settings.rangeValCopy.sizeThreshold":        {{"disable-all": true, "enabled-checks": []any{"rangeValCopy"}}, {"disable-all": true, "enabled-checks": []any{"rangeValCopy"}, "settings": map[string]any{"rangeValCopy": map[string]any{"sizeThreshold": 8}}}},
			"settings.rangeValCopy.skipTestFuncs":        {{"disable-all": true, "enabled-checks": []any{"rangeValCopy"}}, {"disable-all": true, "enabled-checks": []any{"rangeValCopy"}, "settings": map[string]any{"rangeValCopy": map[string]any{"skipTestFuncs": false}}}},
			"settings.tooManyResultsChecker.maxResults":  {{"disable-all": true, "enabled-checks": []any{"tooManyResultsChecker"}}, {"disable-all": true, "enabled-checks": []any{"tooManyResultsChecker"}, "settings": map[string]any{"tooManyResultsChecker": map[string]any{"maxResults": 1}}}},
			"settings.truncateCmp.skipArchDependent":     {{"disable-all": true, "enabled-checks": []any{"truncateCmp"}}, {"disable-all": true, "enabled-checks": []any{"truncateCmp"}, "settings": map[string]any{"truncateCmp": map[string]any{"skipArchDependent": false}}}},
			"settings.underef.skipRecvDeref":             {{"disable-all": true, "enabled-checks": []any{"underef"}}, {"disable-all": true, "enabled-checks": []any{"underef"}, "settings": map[string]any{"underef": map[string]any{"skipRecvDeref": false}}}},
			"settings.unnamedResult.checkExported":       {{"disable-all": true, "enabled-checks": []any{"unnamedResult"}}, {"disable-all": true, "enabled-checks": []any{"unnamedResult"}, "settings": map[string]any{"unnamedResult": map[string]any{"checkExported": true}}}},
			"settings.ruleguard.rules":                   {{"disable-all": true, "enabled-checks": []any{"ruleguard"}}, {"disable-all": true, "enabled-checks": []any{"ruleguard"}, "settings": map[string]any{"ruleguard": map[string]any{"rules": "${base-path}/_rules/r.go"}}}},
			"settings.ruleguard.enable":                  {{"disable-all": true, "enabled-checks": []any{"ruleguard"}, "settings": map[string]any{"ruleguard": map[string]any{"rules": "${base-path}/_rules/r.go"}}}, {"disable-all": true, "enabled-checks": []any{"ruleguard"}, "settings": map[string]any{"ruleguard": map[string]any{"rules": "${base-path}/_rules/r.go", "enable": "countZero"}}}},
			"settings.ruleguard.disable":                 {{"disable-all": true, "enabled-checks": []any{"ruleguard"}, "settings": map[string]any{"ruleguard": map[string]any{"rules": "${base-path}/_rules/r.go"}}}, {"disable-all": true, "enabled-checks": []any{"ruleguard"}, "settings": map[string]any{"ruleguard": map[string]any{"rules": "${base-path}/_rules/r.go", "disable": "countZero"}}}},
			"settings.ruleguard.failOn":                  {{"disable-all": true, "enabled-checks": []any{"ruleguard"}, "settings": map[string]any{"ruleguard": map[string]any{"rules": "${base-path}/_rules/r.go,${base-path}/_rules/bad.go"}}}, {"disable-all": true, "enabled-checks": []any{"ruleguard"}, "settings": map[string]any{"ruleguard": map[string]any{"rules": "${base-path}/_rules/r.go,${base-path}/_rules/bad.go", "failOn": "dsl"}}}},
			"settings.ruleguard.debug":                   {{"disable-all": true, "enabled-checks": []any{"ruleguard"}, "settings": map[string]any{"ruleguard": map[string]any{"rules": "${base-path}/_rules/r.go"}}}, {"disable-all": true, "enabled-checks": []any{"ruleguard"}, "settings": map[string]any{"ruleguard": map[string]any{"rules": "${base-path}/_rules/r.go", "debug": "whereFalse"}}}},
			"enabled-checks[]=ruleguard":                 {{"disable-all": true, "enabled-tags": []any{"performance"}, "settings": map[string]any{"ruleguard": map[string]any{"rules": "${base-path}/_rules/r.go"}}}, {"disable-all": true, "enabled-tags": []any{"performance"}, "enabled-checks": []any{"ruleguard"}, "settings": map[string]any{"ruleguard": map[string]any{"rules": "${base-path}/_rules/r.go"}}}},
			"disabled-checks[]=ruleguard":                {{"enable-all": true, "settings": map[string]any{"ruleguard": map[string]any{"rules": "${base-path}/_rules/r.go"}}}, {"enable-all": true, "disabled-checks": []any{"ruleguard"}, "settings": map[string]any{"ruleguard": map[string]any{"rules": "${base-path}/_rules/r.go"}}}},
		},
	},
	"gosec": {
		Upstream: "gosec",
		Repo:     []string{"lint/typed/native/testdata/upstream/gosec/go1.26", "lint/typed/native/testdata/extra/gosec/go1.26"},
		Context: map[string]map[string]any{
			"excludes": {"config": map[string]any{"G307": "0600"}},
		},
		Pairs: map[string][2]map[string]any{
			"excludes[]=G702": {
				{"excludes": []any{"G204"}, "config": map[string]any{"G307": "0600"}},
				{"excludes": []any{"G204", "G702"}, "config": map[string]any{"G307": "0600"}},
			},
		},
		Equivalent: map[string]string{
			"concurrency": "gosec's Analyzer.CheckRules and CheckAnalyzers, the two calls golangci-lint makes, run the rules in order and bound the analyzers with max(concurrency, 1) into slots indexed by analyzer, so no value reorders or drops an issue",
		},
		Values: map[string][]any{
			"concurrency": {1, 4},
			"config": {
				map[string]any{"global": map[string]any{"nosec": true}},
				map[string]any{"global": map[string]any{"audit": true}},
				map[string]any{"G101": map[string]any{"pattern": "(?i)token"}},
			},
		},
	},
	"revive": {
		Upstream: "revive",
		Repo:     []string{"lint/typed/native/testdata/upstream/revive/go1.24"},
		Required: map[string]map[string]any{
			"directives[]": {"name": "specify-disable-reason"},
			"rules[]":      {"name": "unused-parameter"},
		},
		Pairs: map[string][2]map[string]any{
			"directives[].name=specify-disable-reason": {
				{"severity": "warning"},
				{"severity": "warning", "directives": []any{map[string]any{"name": "specify-disable-reason"}}},
			},
			"enable-all-rules": {
				{"severity": "warning"},
				{"severity": "warning", "enable-all-rules": true},
			},
			"enable-default-rules": {
				{"severity": "warning"},
				{"severity": "warning", "enable-default-rules": true},
			},
		},
		Equivalent: map[string]string{
			"directives[].arguments":        "ReviveDirective of golangci-lint 2.15.0 has only name and severity, and createConfigMap passes a directive's severity alone",
			"directives[].exclude[]":        "ReviveDirective of golangci-lint 2.15.0 has only name and severity, and createConfigMap passes a directive's severity alone",
			"directives[].severity=warning": "normalizeConfig of revive.go defaults the severity to warning, which a directive without one inherits",
			"rules[].severity=warning":      "normalizeConfig of revive.go defaults the severity to warning, which a rule without one inherits",
		},
		Output: map[string]string{
			"directives[].severity=error": "checkstyle",
			"rules[].severity=error":      "checkstyle",
		},
		Values: map[string][]any{
			"confidence":             {0.1, 0.9, 1},
			"max-open-files":         {1, 2},
			"directives[].arguments": {[]any{"x"}},
			"directives[].exclude[]": {"**/*.go", "TEST"},
			"rules[].arguments":      {[]any{map[string]any{"allowRegex": "^a"}}},
			"rules[].exclude[]":      {"**/*.go", "TEST"},
			"error-code":             {1, 2},
			"warning-code":           {1, 2},
		},
	},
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
	"swaggo": {
		Cases: map[string]Case{
			"annotations": {Unit: "api"},
			"clean":       {Unit: "clean"},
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

func staticcheckPairs() map[string][2]map[string]any {
	pairs := map[string][2]map[string]any{}
	groups := []string{"SA*", "SA1*", "SA2*", "SA3*", "SA4*", "SA5*", "SA6*", "SA9*", "ST*", "ST1*", "S*", "S1*", "QF*", "QF1*"}
	for _, check := range append(groups, typed.Members["staticcheck"]...) {
		switch check {
		case "S1029", "SA1027", "SA5005", "SA6003", "SA9007", "ST1023":
			continue
		}
		on := map[string]any{"checks": []any{check}}
		pairs["checks[]="+check] = [2]map[string]any{{"checks": []any{"-all"}}, on}
		pairs["checks[]=-"+check] = [2]map[string]any{on, {"checks": []any{check, "-" + check}}}
	}
	return pairs
}

const govetAssembly = "asmdecl and framepointer report on .s files, which golangci-lint 2.15.0 filters out in processors.InvalidIssue.shouldPassIssue"
const govetAtomicAlign = "x/tools atomicalign.run returns immediately on 64-bit platforms, and the recorder and gate clear GOARCH"

func govetFindcallPair(key, mode string) [2]map[string]any {
	settings := map[string]any{"findcall": map[string]any{"name": "logf"}}
	return [2]map[string]any{
		{mode: true, "settings": settings},
		{mode: true, "settings": settings, key: []any{"findcall"}},
	}
}

const errorlintPkg = "example.com/m/x-errlint/pkg"

func errorlintPair(key, baseErr, variantErr, baseFun, variantFun string) [2]map[string]any {
	entry := func(err, fun string) map[string]any {
		return map[string]any{key: []any{map[string]any{"err": err, "fun": fun}}}
	}
	return [2]map[string]any{entry(baseErr, baseFun), entry(variantErr, variantFun)}
}
