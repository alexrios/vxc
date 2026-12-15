module github.com/versatile-sh/vxc/lint

go 1.27.3

require (
	4d63.com/gocheckcompilerdirectives v1.4.0
	4d63.com/gochecknoglobals v0.2.2
	codeberg.org/chavacava/garif v0.2.1
	codeberg.org/polyfloyd/go-errorlint v1.9.0
	dev.gaijin.team/go/exhaustruct/v4 v4.0.0
	dev.gaijin.team/go/exhaustruct/v5 v5.2.0
	github.com/4meepo/tagalign v1.4.4
	github.com/Abirdcfly/dupword v0.1.8
	github.com/AdminBenni/iota-mixing v1.0.0
	github.com/AlwxSin/noinlineerr v1.0.6
	github.com/Antonboom/errname v1.1.2
	github.com/Antonboom/nilnil v1.1.2
	github.com/Antonboom/testifylint v1.6.4
	github.com/BurntSushi/toml v1.6.0
	github.com/ClickHouse/clickhouse-go-linter v1.2.1
	github.com/Djarvur/go-err113 v0.1.1
	github.com/Masterminds/semver/v3 v3.5.0
	github.com/MirrexOne/unqueryvet v1.5.4
	github.com/alecthomas/go-check-sumtype v0.5.1-0.20260828200218-ae6904d28606
	github.com/alexkohler/nakedret/v2 v2.0.6
	github.com/alexkohler/prealloc v1.1.0
	github.com/alingse/asasalint v0.0.11
	github.com/alingse/nilnesserr v0.2.0
	github.com/ashanbrown/forbidigo/v2 v2.3.1
	github.com/ashanbrown/makezero/v2 v2.2.1
	github.com/bkielbasa/cyclop v1.2.3
	github.com/blizzy78/varnamelen v0.8.0
	github.com/bombsimon/wsl/v4 v4.7.0
	github.com/breml/bidichk v0.3.4
	github.com/breml/errchkjson v0.4.1
	github.com/butuzov/ireturn v0.4.1
	github.com/butuzov/mirror v1.3.3
	github.com/catenacyber/perfsprint v0.10.1
	github.com/charithe/durationcheck v0.0.11
	github.com/curioswitch/go-reassign v0.3.0
	github.com/ettle/strcase v0.2.0
	github.com/fatih/color v1.19.0
	github.com/fatih/structtag v1.2.0
	github.com/fzipp/gocyclo v0.6.0
	github.com/ghostiam/protogetter v1.0.1
	github.com/go-critic/go-critic v0.15.0
	github.com/go-toolsmith/astcast v1.1.0
	github.com/go-toolsmith/astcopy v1.1.0
	github.com/go-toolsmith/astequal v1.2.0
	github.com/go-toolsmith/astfmt v1.1.0
	github.com/go-toolsmith/astp v1.1.0
	github.com/go-toolsmith/strparse v1.1.0
	github.com/go-toolsmith/typep v1.1.0
	github.com/gobwas/glob v0.2.3
	github.com/godoc-lint/godoc-lint v0.11.4
	github.com/golangci/asciicheck v0.5.0
	github.com/golangci/canonicalheader v0.0.0-20260928145534-e18e5c5a078f
	github.com/golangci/dupl v0.0.0-20260401084720-c99c5cf5c202
	github.com/golangci/go-printf-func-name v0.1.1
	github.com/golangci/misspell v0.8.0
	github.com/golangci/revgrep v0.8.0
	github.com/golangci/rowserrcheck v0.0.0-20261005233414-e0740d52dee8
	github.com/golangci/unconvert v0.0.0-20250410112200-a129a6e6413e
	github.com/google/go-cmp v0.7.0
	github.com/gordonklaus/ineffassign v0.2.0
	github.com/gostaticanalysis/forcetypeassert v0.2.0
	github.com/jgautheron/goconst v1.11.0
	github.com/jjti/go-spancheck v0.6.5
	github.com/julz/importas v0.2.0
	github.com/karamaru-alpha/copyloopvar v1.2.2
	github.com/kisielk/errcheck v1.30.0
	github.com/kulti/thelper v0.7.1
	github.com/kunwardeep/paralleltest v1.0.16
	github.com/ldez/exptostd v0.4.5
	github.com/ldez/gomoddirectives v0.10.0
	github.com/ldez/usetesting v0.5.0
	github.com/macabu/inamedparam v0.2.0
	github.com/manuelarte/embeddedstructfieldcheck v0.4.0
	github.com/manuelarte/funcorder v0.6.0
	github.com/maratori/testableexamples v1.0.1
	github.com/maratori/testpackage v1.1.2
	github.com/matoous/godox v1.1.0
	github.com/mitchellh/mapstructure v1.5.0
	github.com/nakabonne/nestif v0.3.1
	github.com/nishanths/exhaustive v0.15.0
	github.com/nishanths/predeclared v0.3.0
	github.com/nunnatsa/ginkgolinter v0.24.0
	github.com/prometheus/client_golang v1.14.0
	github.com/prometheus/client_model v0.3.0
	github.com/quasilyte/go-ruleguard v0.4.5
	github.com/quasilyte/regex/syntax v0.0.0-20210819130434-b3f0c404a727
	github.com/raeperd/recvcheck v0.3.1
	github.com/ryancurrah/gomodguard v1.4.1
	github.com/ryancurrah/gomodguard/v2 v2.1.3
	github.com/sanposhiho/wastedassign/v2 v2.1.0
	github.com/sashamelentyev/interfacebloat v1.1.0
	github.com/sashamelentyev/usestdlibvars v1.29.0
	github.com/ssgreg/nlreturn/v2 v2.2.1
	github.com/stbenjam/no-sprintf-host-port v0.3.1
	github.com/tetafro/godot v1.5.6
	github.com/timonwong/loggercheck v0.13.0
	github.com/tommy-muehle/go-mnd/v2 v2.5.1
	github.com/ultraware/funlen v0.2.0
	github.com/ultraware/whitespace v0.2.0
	github.com/uudashr/gocognit v1.3.0
	github.com/uudashr/iface v1.5.3
	github.com/versatile-sh/vxc/fmt v0.5.1
	github.com/versatile-sh/vxc/kit v0.5.1
	github.com/versatile-sh/vxc/parser v0.5.1
	github.com/versatile-sh/vxc/tools/staticcheck v0.5.1
	github.com/yagipy/maintidx v1.0.0
	github.com/yeya24/promlinter v0.3.0
	gitlab.com/bosi/decorder v0.4.2
	go.augendre.info/arangolint v0.4.0
	go.augendre.info/fatcontext v0.10.1
	go.yaml.in/yaml/v3 v3.0.6
	golang.org/x/exp/typeparams v0.0.0-20260811152304-ee035b5b010f
	golang.org/x/mod v0.43.0
	golang.org/x/sync v0.25.0
	golang.org/x/tools v0.53.0
	golang.org/x/tools/go/expect v0.1.1-deprecated
	mvdan.cc/unparam v0.0.0-20260823230713-2fa3d841b0c8
)

require (
	dev.gaijin.team/go/golib v0.8.1 // indirect
	github.com/alfatraining/structtag v1.0.0 // indirect
	github.com/beorn7/perks v1.0.1 // indirect
	github.com/cespare/xxhash/v2 v2.1.2 // indirect
	github.com/daixiang0/gci v0.14.0 // indirect
	github.com/dave/dst v0.28.0 // indirect
	github.com/golang/protobuf v1.5.2 // indirect
	github.com/klauspost/cpuid/v2 v2.2.10 // indirect
	github.com/ldez/grignotin v0.10.1 // indirect
	github.com/mattn/go-colorable v0.1.14 // indirect
	github.com/mattn/go-isatty v0.0.22 // indirect
	github.com/matttproud/golang_protobuf_extensions v1.0.4 // indirect
	github.com/prometheus/common v0.39.0 // indirect
	github.com/prometheus/procfs v0.8.0 // indirect
	github.com/quasilyte/gogrep v0.5.0 // indirect
	github.com/quasilyte/stdinfo v0.0.0-20220114132959-f7386bf02567 // indirect
	github.com/zeebo/xxh3 v1.1.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
	golang.org/x/text v0.41.0 // indirect
	google.golang.org/protobuf v1.28.1 // indirect
	mvdan.cc/gofumpt v0.12.0 // indirect
)

// Tags of an earlier history of this repository, published before v0.1.0.
retract [v0.2.0, v0.3.0]
