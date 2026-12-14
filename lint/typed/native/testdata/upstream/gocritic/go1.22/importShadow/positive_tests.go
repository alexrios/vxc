package checker_test

import (
	"fmt"
	"math"

	mymath1 "math"
	mymath2 "math"

	"github.com/go-critic/go-critic/linter"
)

var _ = mymath1.E
var _ = mymath2.E

func shadowImportedPackages() {
	fmt.Printf("Hello PI=%v, Info=%v", math.Pi, linter.CheckerInfo{})

	/*! shadow of imported package 'math' */
	math := "some math" /* //@ diag("importShadow: shadow of imported package 'math'") */
	/*! shadow of imported from 'github.com/go-critic/go-critic/linter' package 'linter' */
	linter := "some lint" /* //@ diag("importShadow: shadow of imported from 'github.com/go-critic/go-critic/linter' package 'linter'") */

	fmt.Printf("Hello math=%v, lint=%v", math, linter)
}

func genDeclShadow() {
	/*! shadow of imported package 'math' */
	const math = 1 /* //@ diag("importShadow: shadow of imported package 'math'") */
	var (
		/*! shadow of imported package 'fmt' */
		fmt = 2 /* //@ diag("importShadow: shadow of imported package 'fmt'") */
		/*! shadow of imported from 'github.com/go-critic/go-critic/linter' package 'linter' */
		linter = 3 /* //@ diag("importShadow: shadow of imported from 'github.com/go-critic/go-critic/linter' package 'linter'") */
	)
	_, _ = fmt, linter
}

/*! shadow of imported package 'math' */
/*! shadow of imported package 'fmt' */
func shadowedByParam1(math string, fmt int) {} /* //@ diag("importShadow: shadow of imported package 'math'") diag("importShadow: shadow of imported package 'fmt'") */

/*! shadow of imported package 'math' */
/*! shadow of imported package 'fmt' */
func shadowedByParam2() (math string, fmt int) { return } /* //@ diag("importShadow: shadow of imported package 'math'") diag("importShadow: shadow of imported package 'fmt'") */

type shadower struct{}

/*! shadow of imported package 'fmt' */
func (fmt shadower) f() {} /* //@ diag("importShadow: shadow of imported package 'fmt'") */

/*! shadow of imported package 'mymath1' */
func renamedImportShadow1(mymath1 int) {} /* //@ diag("importShadow: shadow of imported package 'mymath1'") */

/*! shadow of imported package 'mymath2' */
func renamedImportShadow2(mymath2 int) {} /* //@ diag("importShadow: shadow of imported package 'mymath2'") */
