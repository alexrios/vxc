package checkers

import (
	"fmt"
	"go/ast"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/ast/inspector"

	"github.com/versatile-sh/vxc/lint/typed/native/testifylint/analysisutil"
	"github.com/versatile-sh/vxc/lint/typed/native/testifylint/testify"
)

// SuiteMethodSignature validates Testify suite test and hook signatures.
type SuiteMethodSignature struct{}

// NewSuiteMethodSignature creates the "suite-method-signature" checker.
func NewSuiteMethodSignature() SuiteMethodSignature { return SuiteMethodSignature{} }

// Name returns the testifylint checker name "suite-method-signature".
func (SuiteMethodSignature) Name() string { return "suite-method-signature" }

// Check reports invalid suite test signatures and hooks that conflict with suite interfaces.
func (checker SuiteMethodSignature) Check(pass *analysis.Pass, insp *inspector.Inspector) (diags []analysis.Diagnostic) {
	insp.Preorder([]ast.Node{(*ast.FuncDecl)(nil)}, func(node ast.Node) {
		fd := node.(*ast.FuncDecl)
		if !isSuiteMethod(pass, fd) {
			return
		}

		methodName := fd.Name.Name
		rcv := fd.Recv.List[0]

		if isSuiteTestMethod(methodName) {
			if fd.Type.Params.NumFields() > 0 || fd.Type.Results.NumFields() > 0 {
				const msg = "test method should not have any arguments or returning values"
				diags = append(diags, *newDiagnostic(checker.Name(), fd, msg))
				return
			}
		}

		iface, ok := suiteMethodToInterface[methodName]
		if !ok {
			return
		}
		ifaceObj := analysisutil.ObjectOf(pass.Pkg, testify.SuitePkgPath, iface)
		if ifaceObj == nil {
			return
		}
		if !implements(pass, rcv.Type, ifaceObj) {
			msg := fmt.Sprintf("method conflicts with %s.%s interface", testify.SuitePkgName, iface)
			diags = append(diags, *newDiagnostic(checker.Name(), fd, msg))
		}
	})
	return diags
}

var suiteMethodToInterface = map[string]string{

	"SetupSuite":      "SetupAllSuite",
	"SetupTest":       "SetupTestSuite",
	"TearDownSuite":   "TearDownAllSuite",
	"TearDownTest":    "TearDownTestSuite",
	"BeforeTest":      "BeforeTest",
	"AfterTest":       "AfterTest",
	"HandleStats":     "WithStats",
	"SetupSubTest":    "SetupSubTest",
	"TearDownSubTest": "TearDownSubTest",
}
