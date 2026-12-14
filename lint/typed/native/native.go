// Package native lists the analyzers ported into vxc, each reporting exactly what the hosted upstream one of its name
// reports: Checks take no settings, Linters are hosted linters ported with their settings.
package native

import (
	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typed/govetflag"
	"github.com/versatile-sh/vxc/lint/typed/native/appends"
	"github.com/versatile-sh/vxc/lint/typed/native/arangolint"
	"github.com/versatile-sh/vxc/lint/typed/native/asasalint"
	"github.com/versatile-sh/vxc/lint/typed/native/asciicheck"
	"github.com/versatile-sh/vxc/lint/typed/native/asmdecl"
	"github.com/versatile-sh/vxc/lint/typed/native/assign"
	"github.com/versatile-sh/vxc/lint/typed/native/atomic"
	"github.com/versatile-sh/vxc/lint/typed/native/atomicalign"
	"github.com/versatile-sh/vxc/lint/typed/native/bidichk"
	"github.com/versatile-sh/vxc/lint/typed/native/bodyclose"
	"github.com/versatile-sh/vxc/lint/typed/native/bools"
	"github.com/versatile-sh/vxc/lint/typed/native/buildtag"
	"github.com/versatile-sh/vxc/lint/typed/native/canonicalheader"
	"github.com/versatile-sh/vxc/lint/typed/native/cgocall"
	"github.com/versatile-sh/vxc/lint/typed/native/clickhouselint"
	"github.com/versatile-sh/vxc/lint/typed/native/composite"
	"github.com/versatile-sh/vxc/lint/typed/native/containedctx"
	"github.com/versatile-sh/vxc/lint/typed/native/contextcheck"
	"github.com/versatile-sh/vxc/lint/typed/native/copylocks"
	"github.com/versatile-sh/vxc/lint/typed/native/copyloopvar"
	"github.com/versatile-sh/vxc/lint/typed/native/cyclop"
	"github.com/versatile-sh/vxc/lint/typed/native/decorder"
	"github.com/versatile-sh/vxc/lint/typed/native/deepequalerrors"
	"github.com/versatile-sh/vxc/lint/typed/native/defers"
	"github.com/versatile-sh/vxc/lint/typed/native/directive"
	"github.com/versatile-sh/vxc/lint/typed/native/dupl"
	"github.com/versatile-sh/vxc/lint/typed/native/dupword"
	"github.com/versatile-sh/vxc/lint/typed/native/durationcheck"
	"github.com/versatile-sh/vxc/lint/typed/native/embeddedstructfieldcheck"
	"github.com/versatile-sh/vxc/lint/typed/native/err113"
	"github.com/versatile-sh/vxc/lint/typed/native/errcheck"
	"github.com/versatile-sh/vxc/lint/typed/native/errchkjson"
	"github.com/versatile-sh/vxc/lint/typed/native/errname"
	"github.com/versatile-sh/vxc/lint/typed/native/errorlint"
	"github.com/versatile-sh/vxc/lint/typed/native/errorsas"
	"github.com/versatile-sh/vxc/lint/typed/native/exhaustive"
	"github.com/versatile-sh/vxc/lint/typed/native/exhaustruct"
	"github.com/versatile-sh/vxc/lint/typed/native/exhaustructv5"
	"github.com/versatile-sh/vxc/lint/typed/native/exptostd"
	"github.com/versatile-sh/vxc/lint/typed/native/fatcontext"
	"github.com/versatile-sh/vxc/lint/typed/native/fieldalignment"
	"github.com/versatile-sh/vxc/lint/typed/native/findcall"
	"github.com/versatile-sh/vxc/lint/typed/native/forbidigo"
	"github.com/versatile-sh/vxc/lint/typed/native/forcetypeassert"
	"github.com/versatile-sh/vxc/lint/typed/native/framepointer"
	"github.com/versatile-sh/vxc/lint/typed/native/funcorder"
	"github.com/versatile-sh/vxc/lint/typed/native/funlen"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter"
	"github.com/versatile-sh/vxc/lint/typed/native/gocheckcompilerdirectives"
	"github.com/versatile-sh/vxc/lint/typed/native/gochecknoglobals"
	"github.com/versatile-sh/vxc/lint/typed/native/gochecksumtype"
	"github.com/versatile-sh/vxc/lint/typed/native/gocognit"
	"github.com/versatile-sh/vxc/lint/typed/native/goconst"
	"github.com/versatile-sh/vxc/lint/typed/native/gocritic"
	"github.com/versatile-sh/vxc/lint/typed/native/gocyclo"
	"github.com/versatile-sh/vxc/lint/typed/native/godoclint"
	"github.com/versatile-sh/vxc/lint/typed/native/godot"
	"github.com/versatile-sh/vxc/lint/typed/native/godox"
	"github.com/versatile-sh/vxc/lint/typed/native/gomoddirectives"
	"github.com/versatile-sh/vxc/lint/typed/native/gomodguard"
	"github.com/versatile-sh/vxc/lint/typed/native/gomodguardv2"
	"github.com/versatile-sh/vxc/lint/typed/native/goprintffuncname"
	"github.com/versatile-sh/vxc/lint/typed/native/gosec"
	"github.com/versatile-sh/vxc/lint/typed/native/hostport"
	"github.com/versatile-sh/vxc/lint/typed/native/httpmux"
	"github.com/versatile-sh/vxc/lint/typed/native/httpresponse"
	"github.com/versatile-sh/vxc/lint/typed/native/iface"
	"github.com/versatile-sh/vxc/lint/typed/native/ifaceassert"
	"github.com/versatile-sh/vxc/lint/typed/native/importas"
	"github.com/versatile-sh/vxc/lint/typed/native/inamedparam"
	"github.com/versatile-sh/vxc/lint/typed/native/ineffassign"
	"github.com/versatile-sh/vxc/lint/typed/native/inline"
	"github.com/versatile-sh/vxc/lint/typed/native/interfacebloat"
	"github.com/versatile-sh/vxc/lint/typed/native/intrange"
	"github.com/versatile-sh/vxc/lint/typed/native/iotamixing"
	"github.com/versatile-sh/vxc/lint/typed/native/ireturn"
	"github.com/versatile-sh/vxc/lint/typed/native/loggercheck"
	"github.com/versatile-sh/vxc/lint/typed/native/loopclosure"
	"github.com/versatile-sh/vxc/lint/typed/native/lostcancel"
	"github.com/versatile-sh/vxc/lint/typed/native/maintidx"
	"github.com/versatile-sh/vxc/lint/typed/native/makezero"
	"github.com/versatile-sh/vxc/lint/typed/native/mirror"
	"github.com/versatile-sh/vxc/lint/typed/native/misspell"
	"github.com/versatile-sh/vxc/lint/typed/native/mnd"
	"github.com/versatile-sh/vxc/lint/typed/native/modernize"
	"github.com/versatile-sh/vxc/lint/typed/native/musttag"
	"github.com/versatile-sh/vxc/lint/typed/native/nakedret"
	"github.com/versatile-sh/vxc/lint/typed/native/nestif"
	"github.com/versatile-sh/vxc/lint/typed/native/nilerr"
	"github.com/versatile-sh/vxc/lint/typed/native/nilfunc"
	"github.com/versatile-sh/vxc/lint/typed/native/nilness"
	"github.com/versatile-sh/vxc/lint/typed/native/nilnesserr"
	"github.com/versatile-sh/vxc/lint/typed/native/nilnil"
	"github.com/versatile-sh/vxc/lint/typed/native/nlreturn"
	"github.com/versatile-sh/vxc/lint/typed/native/noctx"
	"github.com/versatile-sh/vxc/lint/typed/native/noinlineerr"
	"github.com/versatile-sh/vxc/lint/typed/native/nosprintfhostport"
	"github.com/versatile-sh/vxc/lint/typed/native/paralleltest"
	"github.com/versatile-sh/vxc/lint/typed/native/perfsprint"
	"github.com/versatile-sh/vxc/lint/typed/native/prealloc"
	"github.com/versatile-sh/vxc/lint/typed/native/predeclared"
	"github.com/versatile-sh/vxc/lint/typed/native/printf"
	"github.com/versatile-sh/vxc/lint/typed/native/promlinter"
	"github.com/versatile-sh/vxc/lint/typed/native/protogetter"
	"github.com/versatile-sh/vxc/lint/typed/native/qf1001"
	"github.com/versatile-sh/vxc/lint/typed/native/qf1002"
	"github.com/versatile-sh/vxc/lint/typed/native/qf1003"
	"github.com/versatile-sh/vxc/lint/typed/native/qf1004"
	"github.com/versatile-sh/vxc/lint/typed/native/qf1005"
	"github.com/versatile-sh/vxc/lint/typed/native/qf1006"
	"github.com/versatile-sh/vxc/lint/typed/native/qf1007"
	"github.com/versatile-sh/vxc/lint/typed/native/qf1008"
	"github.com/versatile-sh/vxc/lint/typed/native/qf1009"
	"github.com/versatile-sh/vxc/lint/typed/native/qf1010"
	"github.com/versatile-sh/vxc/lint/typed/native/qf1011"
	"github.com/versatile-sh/vxc/lint/typed/native/qf1012"
	"github.com/versatile-sh/vxc/lint/typed/native/reassign"
	"github.com/versatile-sh/vxc/lint/typed/native/recvcheck"
	"github.com/versatile-sh/vxc/lint/typed/native/reflectvaluecompare"
	"github.com/versatile-sh/vxc/lint/typed/native/revive"
	"github.com/versatile-sh/vxc/lint/typed/native/rowserrcheck"
	"github.com/versatile-sh/vxc/lint/typed/native/s1000"
	"github.com/versatile-sh/vxc/lint/typed/native/s1001"
	"github.com/versatile-sh/vxc/lint/typed/native/s1002"
	"github.com/versatile-sh/vxc/lint/typed/native/s1003"
	"github.com/versatile-sh/vxc/lint/typed/native/s1004"
	"github.com/versatile-sh/vxc/lint/typed/native/s1005"
	"github.com/versatile-sh/vxc/lint/typed/native/s1006"
	"github.com/versatile-sh/vxc/lint/typed/native/s1007"
	"github.com/versatile-sh/vxc/lint/typed/native/s1008"
	"github.com/versatile-sh/vxc/lint/typed/native/s1009"
	"github.com/versatile-sh/vxc/lint/typed/native/s1010"
	"github.com/versatile-sh/vxc/lint/typed/native/s1011"
	"github.com/versatile-sh/vxc/lint/typed/native/s1012"
	"github.com/versatile-sh/vxc/lint/typed/native/s1016"
	"github.com/versatile-sh/vxc/lint/typed/native/s1017"
	"github.com/versatile-sh/vxc/lint/typed/native/s1018"
	"github.com/versatile-sh/vxc/lint/typed/native/s1019"
	"github.com/versatile-sh/vxc/lint/typed/native/s1020"
	"github.com/versatile-sh/vxc/lint/typed/native/s1021"
	"github.com/versatile-sh/vxc/lint/typed/native/s1023"
	"github.com/versatile-sh/vxc/lint/typed/native/s1024"
	"github.com/versatile-sh/vxc/lint/typed/native/s1025"
	"github.com/versatile-sh/vxc/lint/typed/native/s1028"
	"github.com/versatile-sh/vxc/lint/typed/native/s1029"
	"github.com/versatile-sh/vxc/lint/typed/native/s1030"
	"github.com/versatile-sh/vxc/lint/typed/native/s1031"
	"github.com/versatile-sh/vxc/lint/typed/native/s1032"
	"github.com/versatile-sh/vxc/lint/typed/native/s1033"
	"github.com/versatile-sh/vxc/lint/typed/native/s1034"
	"github.com/versatile-sh/vxc/lint/typed/native/s1035"
	"github.com/versatile-sh/vxc/lint/typed/native/s1036"
	"github.com/versatile-sh/vxc/lint/typed/native/s1037"
	"github.com/versatile-sh/vxc/lint/typed/native/s1038"
	"github.com/versatile-sh/vxc/lint/typed/native/s1039"
	"github.com/versatile-sh/vxc/lint/typed/native/s1040"
	"github.com/versatile-sh/vxc/lint/typed/native/sa1000"
	"github.com/versatile-sh/vxc/lint/typed/native/sa1001"
	"github.com/versatile-sh/vxc/lint/typed/native/sa1002"
	"github.com/versatile-sh/vxc/lint/typed/native/sa1003"
	"github.com/versatile-sh/vxc/lint/typed/native/sa1004"
	"github.com/versatile-sh/vxc/lint/typed/native/sa1005"
	"github.com/versatile-sh/vxc/lint/typed/native/sa1006"
	"github.com/versatile-sh/vxc/lint/typed/native/sa1007"
	"github.com/versatile-sh/vxc/lint/typed/native/sa1008"
	"github.com/versatile-sh/vxc/lint/typed/native/sa1010"
	"github.com/versatile-sh/vxc/lint/typed/native/sa1011"
	"github.com/versatile-sh/vxc/lint/typed/native/sa1012"
	"github.com/versatile-sh/vxc/lint/typed/native/sa1013"
	"github.com/versatile-sh/vxc/lint/typed/native/sa1014"
	"github.com/versatile-sh/vxc/lint/typed/native/sa1015"
	"github.com/versatile-sh/vxc/lint/typed/native/sa1016"
	"github.com/versatile-sh/vxc/lint/typed/native/sa1017"
	"github.com/versatile-sh/vxc/lint/typed/native/sa1018"
	"github.com/versatile-sh/vxc/lint/typed/native/sa1019"
	"github.com/versatile-sh/vxc/lint/typed/native/sa1020"
	"github.com/versatile-sh/vxc/lint/typed/native/sa1021"
	"github.com/versatile-sh/vxc/lint/typed/native/sa1023"
	"github.com/versatile-sh/vxc/lint/typed/native/sa1024"
	"github.com/versatile-sh/vxc/lint/typed/native/sa1025"
	"github.com/versatile-sh/vxc/lint/typed/native/sa1026"
	"github.com/versatile-sh/vxc/lint/typed/native/sa1027"
	"github.com/versatile-sh/vxc/lint/typed/native/sa1028"
	"github.com/versatile-sh/vxc/lint/typed/native/sa1029"
	"github.com/versatile-sh/vxc/lint/typed/native/sa1030"
	"github.com/versatile-sh/vxc/lint/typed/native/sa1031"
	"github.com/versatile-sh/vxc/lint/typed/native/sa1032"
	"github.com/versatile-sh/vxc/lint/typed/native/sa2000"
	"github.com/versatile-sh/vxc/lint/typed/native/sa2001"
	"github.com/versatile-sh/vxc/lint/typed/native/sa2002"
	"github.com/versatile-sh/vxc/lint/typed/native/sa2003"
	"github.com/versatile-sh/vxc/lint/typed/native/sa3000"
	"github.com/versatile-sh/vxc/lint/typed/native/sa3001"
	"github.com/versatile-sh/vxc/lint/typed/native/sa4000"
	"github.com/versatile-sh/vxc/lint/typed/native/sa4001"
	"github.com/versatile-sh/vxc/lint/typed/native/sa4003"
	"github.com/versatile-sh/vxc/lint/typed/native/sa4004"
	"github.com/versatile-sh/vxc/lint/typed/native/sa4005"
	"github.com/versatile-sh/vxc/lint/typed/native/sa4006"
	"github.com/versatile-sh/vxc/lint/typed/native/sa4008"
	"github.com/versatile-sh/vxc/lint/typed/native/sa4009"
	"github.com/versatile-sh/vxc/lint/typed/native/sa4010"
	"github.com/versatile-sh/vxc/lint/typed/native/sa4011"
	"github.com/versatile-sh/vxc/lint/typed/native/sa4012"
	"github.com/versatile-sh/vxc/lint/typed/native/sa4013"
	"github.com/versatile-sh/vxc/lint/typed/native/sa4014"
	"github.com/versatile-sh/vxc/lint/typed/native/sa4015"
	"github.com/versatile-sh/vxc/lint/typed/native/sa4016"
	"github.com/versatile-sh/vxc/lint/typed/native/sa4017"
	"github.com/versatile-sh/vxc/lint/typed/native/sa4018"
	"github.com/versatile-sh/vxc/lint/typed/native/sa4019"
	"github.com/versatile-sh/vxc/lint/typed/native/sa4020"
	"github.com/versatile-sh/vxc/lint/typed/native/sa4021"
	"github.com/versatile-sh/vxc/lint/typed/native/sa4022"
	"github.com/versatile-sh/vxc/lint/typed/native/sa4023"
	"github.com/versatile-sh/vxc/lint/typed/native/sa4024"
	"github.com/versatile-sh/vxc/lint/typed/native/sa4025"
	"github.com/versatile-sh/vxc/lint/typed/native/sa4026"
	"github.com/versatile-sh/vxc/lint/typed/native/sa4027"
	"github.com/versatile-sh/vxc/lint/typed/native/sa4028"
	"github.com/versatile-sh/vxc/lint/typed/native/sa4029"
	"github.com/versatile-sh/vxc/lint/typed/native/sa4030"
	"github.com/versatile-sh/vxc/lint/typed/native/sa4031"
	"github.com/versatile-sh/vxc/lint/typed/native/sa4032"
	"github.com/versatile-sh/vxc/lint/typed/native/sa5000"
	"github.com/versatile-sh/vxc/lint/typed/native/sa5001"
	"github.com/versatile-sh/vxc/lint/typed/native/sa5002"
	"github.com/versatile-sh/vxc/lint/typed/native/sa5003"
	"github.com/versatile-sh/vxc/lint/typed/native/sa5004"
	"github.com/versatile-sh/vxc/lint/typed/native/sa5005"
	"github.com/versatile-sh/vxc/lint/typed/native/sa5007"
	"github.com/versatile-sh/vxc/lint/typed/native/sa5008"
	"github.com/versatile-sh/vxc/lint/typed/native/sa5009"
	"github.com/versatile-sh/vxc/lint/typed/native/sa5010"
	"github.com/versatile-sh/vxc/lint/typed/native/sa5012"
	"github.com/versatile-sh/vxc/lint/typed/native/sa6000"
	"github.com/versatile-sh/vxc/lint/typed/native/sa6001"
	"github.com/versatile-sh/vxc/lint/typed/native/sa6002"
	"github.com/versatile-sh/vxc/lint/typed/native/sa6003"
	"github.com/versatile-sh/vxc/lint/typed/native/sa6005"
	"github.com/versatile-sh/vxc/lint/typed/native/sa6006"
	"github.com/versatile-sh/vxc/lint/typed/native/sa9001"
	"github.com/versatile-sh/vxc/lint/typed/native/sa9002"
	"github.com/versatile-sh/vxc/lint/typed/native/sa9003"
	"github.com/versatile-sh/vxc/lint/typed/native/sa9004"
	"github.com/versatile-sh/vxc/lint/typed/native/sa9005"
	"github.com/versatile-sh/vxc/lint/typed/native/sa9006"
	"github.com/versatile-sh/vxc/lint/typed/native/sa9007"
	"github.com/versatile-sh/vxc/lint/typed/native/sa9008"
	"github.com/versatile-sh/vxc/lint/typed/native/sa9009"
	"github.com/versatile-sh/vxc/lint/typed/native/sa9010"
	"github.com/versatile-sh/vxc/lint/typed/native/shadow"
	"github.com/versatile-sh/vxc/lint/typed/native/shift"
	"github.com/versatile-sh/vxc/lint/typed/native/sigchanyzer"
	"github.com/versatile-sh/vxc/lint/typed/native/slog"
	"github.com/versatile-sh/vxc/lint/typed/native/sortslice"
	"github.com/versatile-sh/vxc/lint/typed/native/spancheck"
	"github.com/versatile-sh/vxc/lint/typed/native/sqlclosecheck"
	"github.com/versatile-sh/vxc/lint/typed/native/st1000"
	"github.com/versatile-sh/vxc/lint/typed/native/st1001"
	"github.com/versatile-sh/vxc/lint/typed/native/st1003"
	"github.com/versatile-sh/vxc/lint/typed/native/st1005"
	"github.com/versatile-sh/vxc/lint/typed/native/st1006"
	"github.com/versatile-sh/vxc/lint/typed/native/st1008"
	"github.com/versatile-sh/vxc/lint/typed/native/st1011"
	"github.com/versatile-sh/vxc/lint/typed/native/st1012"
	"github.com/versatile-sh/vxc/lint/typed/native/st1013"
	"github.com/versatile-sh/vxc/lint/typed/native/st1015"
	"github.com/versatile-sh/vxc/lint/typed/native/st1016"
	"github.com/versatile-sh/vxc/lint/typed/native/st1017"
	"github.com/versatile-sh/vxc/lint/typed/native/st1018"
	"github.com/versatile-sh/vxc/lint/typed/native/st1019"
	"github.com/versatile-sh/vxc/lint/typed/native/st1020"
	"github.com/versatile-sh/vxc/lint/typed/native/st1021"
	"github.com/versatile-sh/vxc/lint/typed/native/st1022"
	"github.com/versatile-sh/vxc/lint/typed/native/st1023"
	"github.com/versatile-sh/vxc/lint/typed/native/stdmethods"
	"github.com/versatile-sh/vxc/lint/typed/native/stdversion"
	"github.com/versatile-sh/vxc/lint/typed/native/stringintconv"
	"github.com/versatile-sh/vxc/lint/typed/native/structtag"
	"github.com/versatile-sh/vxc/lint/typed/native/tagalign"
	"github.com/versatile-sh/vxc/lint/typed/native/tagliatelle"
	"github.com/versatile-sh/vxc/lint/typed/native/testableexamples"
	"github.com/versatile-sh/vxc/lint/typed/native/testifylint"
	"github.com/versatile-sh/vxc/lint/typed/native/testinggoroutine"
	"github.com/versatile-sh/vxc/lint/typed/native/testpackage"
	"github.com/versatile-sh/vxc/lint/typed/native/tests"
	"github.com/versatile-sh/vxc/lint/typed/native/thelper"
	"github.com/versatile-sh/vxc/lint/typed/native/timeformat"
	"github.com/versatile-sh/vxc/lint/typed/native/tparallel"
	"github.com/versatile-sh/vxc/lint/typed/native/unconvert"
	"github.com/versatile-sh/vxc/lint/typed/native/unmarshal"
	"github.com/versatile-sh/vxc/lint/typed/native/unparam"
	"github.com/versatile-sh/vxc/lint/typed/native/unqueryvet"
	"github.com/versatile-sh/vxc/lint/typed/native/unreachable"
	"github.com/versatile-sh/vxc/lint/typed/native/unsafeptr"
	"github.com/versatile-sh/vxc/lint/typed/native/unused"
	"github.com/versatile-sh/vxc/lint/typed/native/unusedresult"
	"github.com/versatile-sh/vxc/lint/typed/native/unusedwrite"
	"github.com/versatile-sh/vxc/lint/typed/native/usestdlibvars"
	"github.com/versatile-sh/vxc/lint/typed/native/usetesting"
	"github.com/versatile-sh/vxc/lint/typed/native/varnamelen"
	"github.com/versatile-sh/vxc/lint/typed/native/waitgroup"
	"github.com/versatile-sh/vxc/lint/typed/native/wastedassign"
	"github.com/versatile-sh/vxc/lint/typed/native/whitespace"
	"github.com/versatile-sh/vxc/lint/typed/native/wsl"
	"github.com/versatile-sh/vxc/lint/typed/native/wslv5"
)

// Checks holds the ported checks, each under the name of the hosted analyzer it replaces.
var Checks = []*analysis.Analyzer{
	contextcheck.Analyzer,
	arangolint.Analyzer,
	clickhouselint.Analyzer,
	lostcancel.Analyzer,
	nilerr.Analyzer,
	noctx.Analyzer,
	sqlclosecheck.Analyzer,
	appends.Analyzer,
	asmdecl.Analyzer,
	assign.Analyzer,
	atomic.Analyzer,
	atomicalign.Analyzer,
	bools.Analyzer,
	buildtag.Analyzer,
	cgocall.Analyzer,
	copylocks.Analyzer,
	deepequalerrors.Analyzer,
	defers.Analyzer,
	directive.Analyzer,
	errorsas.Analyzer,
	fieldalignment.Analyzer,
	framepointer.Analyzer,
	hostport.Analyzer,
	httpmux.Analyzer,
	httpresponse.Analyzer,
	ifaceassert.Analyzer,
	loopclosure.Analyzer,
	nilfunc.Analyzer,
	forcetypeassert.Analyzer,
	exptostd.Analyzer,
	err113.Analyzer,
	gochecknoglobals.Default,
	nilness.Analyzer,
	nilnesserr.Analyzer,
	reflectvaluecompare.Analyzer,
	shift.Analyzer,
	sigchanyzer.Analyzer,
	slog.Analyzer,
	sortslice.Analyzer,
	stdmethods.Analyzer,
	stdversion.Analyzer,
	stringintconv.Analyzer,
	structtag.Analyzer,
	tests.Analyzer,
	timeformat.Analyzer,
	unmarshal.Analyzer,
	unreachable.Analyzer,
	unsafeptr.Analyzer,
	unusedwrite.Analyzer,
	waitgroup.Analyzer,
	noinlineerr.Analyzer,
	gocheckcompilerdirectives.Analyzer,
	goprintffuncname.Analyzer,
	nosprintfhostport.Analyzer,
	asciicheck.Analyzer,
	qf1001.Analyzer,
	qf1002.Analyzer,
	qf1003.Analyzer,
	qf1004.Analyzer,
	qf1005.Analyzer,
	qf1006.Analyzer,
	qf1007.Analyzer,
	qf1008.Analyzer,
	qf1009.Analyzer,
	qf1010.Analyzer,
	qf1011.Analyzer,
	qf1012.Analyzer,
	s1000.Analyzer,
	s1001.Analyzer,
	s1002.Analyzer,
	s1003.Analyzer,
	s1004.Analyzer,
	s1005.Analyzer,
	s1006.Analyzer,
	s1007.Analyzer,
	s1008.Analyzer,
	s1009.Analyzer,
	s1010.Analyzer,
	s1011.Analyzer,
	s1012.Analyzer,
	s1016.Analyzer,
	s1017.Analyzer,
	s1018.Analyzer,
	s1019.Analyzer,
	s1020.Analyzer,
	s1021.Analyzer,
	s1023.Analyzer,
	s1024.Analyzer,
	s1025.Analyzer,
	s1028.Analyzer,
	s1029.Analyzer,
	s1030.Analyzer,
	s1031.Analyzer,
	s1032.Analyzer,
	s1033.Analyzer,
	s1034.Analyzer,
	s1035.Analyzer,
	s1036.Analyzer,
	s1037.Analyzer,
	s1038.Analyzer,
	s1039.Analyzer,
	s1040.Analyzer,
	sa1000.Analyzer,
	sa1001.Analyzer,
	sa1002.Analyzer,
	sa1003.Analyzer,
	sa1004.Analyzer,
	sa1005.Analyzer,
	sa1006.Analyzer,
	sa1007.Analyzer,
	sa1008.Analyzer,
	sa1010.Analyzer,
	sa1011.Analyzer,
	sa1012.Analyzer,
	sa1013.Analyzer,
	sa1014.Analyzer,
	sa1015.Analyzer,
	sa1016.Analyzer,
	sa1017.Analyzer,
	sa1018.Analyzer,
	sa1019.Analyzer,
	sa1020.Analyzer,
	sa1021.Analyzer,
	sa1023.Analyzer,
	sa1024.Analyzer,
	sa1025.Analyzer,
	sa1026.Analyzer,
	sa1027.Analyzer,
	sa1028.Analyzer,
	sa1029.Analyzer,
	sa1030.Analyzer,
	sa1031.Analyzer,
	sa1032.Analyzer,
	sa2000.Analyzer,
	sa2001.Analyzer,
	sa2002.Analyzer,
	sa2003.Analyzer,
	sa3000.Analyzer,
	sa3001.Analyzer,
	sa4000.Analyzer,
	sa4001.Analyzer,
	sa4003.Analyzer,
	sa4004.Analyzer,
	sa4005.Analyzer,
	sa4006.Analyzer,
	sa4008.Analyzer,
	sa4009.Analyzer,
	sa4010.Analyzer,
	sa4011.Analyzer,
	sa4012.Analyzer,
	sa4013.Analyzer,
	sa4014.Analyzer,
	sa4015.Analyzer,
	sa4016.Analyzer,
	sa4017.Analyzer,
	sa4018.Analyzer,
	sa4019.Analyzer,
	sa4020.Analyzer,
	sa4021.Analyzer,
	sa4022.Analyzer,
	sa4023.Analyzer,
	sa4024.Analyzer,
	sa4025.Analyzer,
	sa4026.Analyzer,
	sa4027.Analyzer,
	sa4028.Analyzer,
	sa4029.Analyzer,
	sa4030.Analyzer,
	sa4031.Analyzer,
	sa4032.Analyzer,
	sa5000.Analyzer,
	sa5001.Analyzer,
	sa5002.Analyzer,
	sa5003.Analyzer,
	sa5004.Analyzer,
	sa5005.Analyzer,
	sa5007.Analyzer,
	sa5008.Analyzer,
	sa5009.Analyzer,
	sa5010.Analyzer,
	sa5012.Analyzer,
	sa6000.Analyzer,
	sa6001.Analyzer,
	sa6002.Analyzer,
	sa6003.Analyzer,
	sa6005.Analyzer,
	sa6006.Analyzer,
	sa9001.Analyzer,
	sa9002.Analyzer,
	sa9003.Analyzer,
	sa9004.Analyzer,
	sa9005.Analyzer,
	sa9006.Analyzer,
	sa9007.Analyzer,
	sa9008.Analyzer,
	sa9009.Analyzer,
	sa9010.Analyzer,
	st1000.Analyzer,
	st1001.Analyzer,
	st1003.Analyzer,
	st1005.Analyzer,
	st1006.Analyzer,
	st1008.Analyzer,
	st1011.Analyzer,
	st1012.Analyzer,
	st1013.Analyzer,
	st1015.Analyzer,
	st1016.Analyzer,
	st1017.Analyzer,
	st1018.Analyzer,
	st1019.Analyzer,
	st1020.Analyzer,
	st1021.Analyzer,
	st1022.Analyzer,
	st1023.Analyzer,
	containedctx.Analyzer,
	durationcheck.Analyzer,
	errname.New(),
	tparallel.Analyzer,
	mirror.Analyzer,
	wastedassign.Analyzer,
	testableexamples.Analyzer,
	intrange.Analyzer,
}

// Linter is a ported hosted linter: the default analyzer, and Configure, which builds it from its linters.settings entry;
// ConfigureAt, when set, builds it for a run in workdir, for messages that name files relative to it.
type Linter struct {
	Analyzer    *analysis.Analyzer
	Configure   func(settings map[string]any) (*analysis.Analyzer, error)
	ConfigureAt func(settings map[string]any, workdir string) (*analysis.Analyzer, error)
}

// Owned holds the linters vxc implements with no hosted twin, each under its own name, with its settings read by Configure.
var Owned = []Linter{
	{Analyzer: tagliatelle.Analyzer, Configure: tagliatelle.Configure},
	{Analyzer: wslv5.Analyzer, Configure: wslv5.Configure},
	{Analyzer: musttag.Analyzer, Configure: musttag.Configure},
}

// Linters holds the ported hosted linters and go vet passes that take settings, each under the name it replaces.
var Linters = []Linter{
	{Analyzer: revive.Analyzer, Configure: revive.Configure, ConfigureAt: revive.ConfigureAt},
	{Analyzer: gosec.Analyzer, Configure: gosec.Configure},
	{Analyzer: gocritic.Analyzer, Configure: gocritic.Configure},
	{Analyzer: ginkgolinter.Analyzer, Configure: ginkgolinter.Configure},
	{Analyzer: canonicalheader.Analyzer, Configure: canonicalheader.Configure},
	{Analyzer: bodyclose.Analyzer, Configure: bodyclose.Configure},
	{Analyzer: composite.Analyzer, Configure: govetflag.For(composite.Analyzer)},
	{Analyzer: cyclop.Analyzer, Configure: cyclop.Configure},
	{Analyzer: embeddedstructfieldcheck.Analyzer, Configure: embeddedstructfieldcheck.Configure},
	{Analyzer: errcheck.Analyzer, Configure: errcheck.Configure},
	{Analyzer: testpackage.Analyzer, Configure: testpackage.Configure},
	{Analyzer: gocyclo.Analyzer, Configure: gocyclo.Configure},
	{Analyzer: nlreturn.Analyzer, Configure: nlreturn.Configure},
	{Analyzer: inamedparam.Analyzer, Configure: inamedparam.Configure},
	{Analyzer: iotamixing.Analyzer, Configure: iotamixing.Configure},
	{Analyzer: nakedret.Analyzer, Configure: nakedret.Configure},
	{Analyzer: errchkjson.Analyzer, Configure: errchkjson.Configure},
	{Analyzer: forbidigo.Analyzer, Configure: forbidigo.Configure},
	{Analyzer: gomodguardv2.Analyzer, Configure: gomodguardv2.Configure},
	{Analyzer: exhaustive.Analyzer, Configure: exhaustive.Configure},
	{Analyzer: maintidx.Analyzer, Configure: maintidx.Configure},
	{Analyzer: loggercheck.Analyzer, Configure: loggercheck.Configure},
	{Analyzer: funlen.Analyzer, Configure: funlen.Configure},
	{Analyzer: exhaustructv5.Analyzer, Configure: exhaustructv5.Configure},
	{Analyzer: funcorder.Analyzer, Configure: funcorder.Configure},
	{Analyzer: errorlint.Analyzer, Configure: errorlint.Configure},
	{Analyzer: fatcontext.Analyzer, Configure: fatcontext.Configure},
	{Analyzer: gomoddirectives.Analyzer, Configure: gomoddirectives.Configure},
	{Analyzer: exhaustruct.Analyzer, Configure: exhaustruct.Configure},
	{Analyzer: gochecksumtype.Analyzer, Configure: gochecksumtype.Configure},
	{Analyzer: iface.Analyzer, Configure: iface.Configure},
	{Analyzer: interfacebloat.Analyzer, Configure: interfacebloat.Configure},
	{Analyzer: makezero.Analyzer, Configure: makezero.Configure},
	{Analyzer: rowserrcheck.Analyzer, Configure: rowserrcheck.Configure},
	{Analyzer: findcall.Analyzer, Configure: govetflag.For(findcall.Analyzer)},
	{Analyzer: inline.Analyzer, Configure: govetflag.For(inline.Analyzer)},
	{Analyzer: printf.Analyzer, Configure: govetflag.For(printf.Analyzer)},
	{Analyzer: shadow.Analyzer, Configure: govetflag.For(shadow.Analyzer)},
	{Analyzer: spancheck.Analyzer, Configure: spancheck.Configure},
	{Analyzer: testinggoroutine.Analyzer, Configure: govetflag.For(testinggoroutine.Analyzer)},
	{Analyzer: unusedresult.Analyzer, Configure: govetflag.For(unusedresult.Analyzer)},
	{Analyzer: asasalint.Analyzer, Configure: asasalint.Configure},
	{Analyzer: unparam.Analyzer, Configure: unparam.Configure},
	{Analyzer: nestif.Analyzer, Configure: nestif.Configure},
	{Analyzer: usestdlibvars.Analyzer, Configure: usestdlibvars.Configure},
	{Analyzer: misspell.Analyzer, Configure: misspell.Configure},
	{Analyzer: protogetter.Analyzer, Configure: protogetter.Configure},
	{Analyzer: promlinter.Analyzer, Configure: promlinter.Configure},
	{Analyzer: testifylint.Analyzer, Configure: testifylint.Configure},
	{Analyzer: modernize.Analyzer, Configure: modernize.Configure},
	{Analyzer: varnamelen.Analyzer, Configure: varnamelen.Configure},
	{Analyzer: whitespace.Analyzer, Configure: whitespace.Configure},
	{Analyzer: goconst.Analyzer, Configure: goconst.Configure, ConfigureAt: goconst.ConfigureAt},
	{Analyzer: thelper.Analyzer, Configure: thelper.Configure},
	{Analyzer: unconvert.Analyzer, Configure: unconvert.Configure},
	{Analyzer: usetesting.Analyzer, Configure: usetesting.Configure},
	{Analyzer: paralleltest.Analyzer, Configure: paralleltest.Configure},
	{Analyzer: mnd.Analyzer, Configure: mnd.Configure},
	{Analyzer: gomodguard.Analyzer, Configure: gomodguard.Configure},
	{Analyzer: bidichk.Analyzer, Configure: bidichk.Configure},
	{Analyzer: copyloopvar.Analyzer, Configure: copyloopvar.Configure},
	{Analyzer: decorder.Analyzer, Configure: decorder.Configure},
	{Analyzer: dupword.Analyzer, Configure: dupword.Configure},
	{Analyzer: godox.Analyzer, Configure: godox.Configure},
	{Analyzer: unqueryvet.Analyzer, Configure: unqueryvet.Configure},
	{Analyzer: unused.Analyzer, Configure: unused.Configure},
	{Analyzer: gocognit.Analyzer, Configure: gocognit.Configure},
	{Analyzer: importas.Analyzer, Configure: importas.Configure},
	{Analyzer: ireturn.Analyzer, Configure: ireturn.Configure},
	{Analyzer: nilnil.Analyzer, Configure: nilnil.Configure},
	{Analyzer: perfsprint.Analyzer, Configure: perfsprint.Configure},
	{Analyzer: prealloc.Analyzer, Configure: prealloc.Configure},
	{Analyzer: reassign.Analyzer, Configure: reassign.Configure},
	{Analyzer: recvcheck.Analyzer, Configure: recvcheck.Configure},
	{Analyzer: ineffassign.Analyzer, Configure: ineffassign.Configure},
	{Analyzer: godot.Analyzer, Configure: godot.Configure},
	{Analyzer: godoclint.Analyzer, Configure: godoclint.Configure},
	{Analyzer: tagalign.Analyzer, Configure: tagalign.Configure},
	{Analyzer: dupl.Analyzer, Configure: dupl.Configure, ConfigureAt: dupl.ConfigureAt},
	{Analyzer: predeclared.Default, Configure: predeclared.Configure},
	{Analyzer: wsl.Analyzer, Configure: wsl.Configure},
}
