package checker_test

/*! func(a int, b int, c int) could be replaced with func(a, b, c int) */
func extern(a int, b int, c int) {} /* //@ diag("paramTypeCombine: func(a int, b int, c int) could be replaced with func(a, b, c int)") */

/*! func(a int, b int, c int) could be replaced with func(a, b, c int) */
func simple1(a int, b int, c int) {} /* //@ diag("paramTypeCombine: func(a int, b int, c int) could be replaced with func(a, b, c int)") */

/*! func() (a int, b int) could be replaced with func() (a, b int) */
func simple2() (a int, b int) { return 0, 0 } /* //@ diag("paramTypeCombine: func() (a int, b int) could be replaced with func() (a, b int)") */

/*! func() (a int, b int, c int) could be replaced with func() (a, b, c int) */
func simple3() (a int, b int, c int) { return 0, 0, 0 } /* //@ diag("paramTypeCombine: func() (a int, b int, c int) could be replaced with func() (a, b, c int)") */

/*! func(a, b int, c int) could be replaced with func(a, b, c int) */
func mixedStyle1(a, b int, c int) {} /* //@ diag("paramTypeCombine: func(a, b int, c int) could be replaced with func(a, b, c int)") */

/*! func(a, b int, c, d int) could be replaced with func(a, b, c, d int) */
func mixedStyle2(a, b int, c, d int) {} /* //@ diag("paramTypeCombine: func(a, b int, c, d int) could be replaced with func(a, b, c, d int)") */

/*! func(a, b, c int, d int) could be replaced with func(a, b, c, d int) */
func mixedStyle3(a, b, c int, d int) {} /* //@ diag("paramTypeCombine: func(a, b, c int, d int) could be replaced with func(a, b, c, d int)") */

/*! func(a int, b, c, d int) could be replaced with func(a, b, c, d int) */
func mixedStyle4(a int, b, c, d int) {} /* //@ diag("paramTypeCombine: func(a int, b, c, d int) could be replaced with func(a, b, c, d int)") */

/*! func(a, b int, c, d int, e, f int, g int) could be replaced with func(a, b, c, d, e, f, g int) */
func mixedStyle5(a, b int, c, d int, e, f int, g int) {} /* //@ diag("paramTypeCombine: func(a, b int, c, d int, e, f int, g int) could be replaced with func(a, b, c, d, e, f, g int)") */

/*! func() (a, b int, c int) could be replaced with func() (a, b, c int) */
func mixedStyle6() (a, b int, c int) { return 0, 0, 0 } /* //@ diag("paramTypeCombine: func() (a, b int, c int) could be replaced with func() (a, b, c int)") */

/*! func() (a, b int, c, d int) could be replaced with func() (a, b, c, d int) */
func mixedStyle7() (a, b int, c, d int) { return 0, 0, 0, 0 } /* //@ diag("paramTypeCombine: func() (a, b int, c, d int) could be replaced with func() (a, b, c, d int)") */

/*! func(a int, b, c int) (d int, e int) could be replaced with func(a, b, c int) (d, e int) */
func mixedStyle8(a int, b, c int) (d int, e int) { return a, c } /* //@ diag("paramTypeCombine: func(a int, b, c int) (d int, e int) could be replaced with func(a, b, c int) (d, e int)") */

/*! func(a int, b int, c int64, d int, e, f int64, _, g int64, h int, k int) could be replaced with func(a, b int, c int64, d int, e, f, _, g int64, h, k int) */
func mixedTypeWarn(a int, b int, c int64, d int, e, f int64, _, g int64, h int, k int) {} /* //@ diag("paramTypeCombine: func(a int, b int, c int64, d int, e, f int64, _, g int64, h int, k int) could be replaced with func(a, b int, c int64, d int, e, f, _, g int64, h, k int)") */

/*! func(_, _ int, _ int, _ int32) could be replaced with func(_, _, _ int, _ int32) */
func withBlank1(_, _ int, _ int, _ int32) {} /* //@ diag("paramTypeCombine: func(_, _ int, _ int, _ int32) could be replaced with func(_, _, _ int, _ int32)") */

/*! func() (_, _ int, _ int, _ int32) could be replaced with func() (_, _, _ int, _ int32) */
func withBlank2() (_, _ int, _ int, _ int32) { return } /* //@ diag("paramTypeCombine: func() (_, _ int, _ int, _ int32) could be replaced with func() (_, _, _ int, _ int32)") */

/*! func[T any]() (a T, b T, c T) could be replaced with func[T any]() (a, b, c T) */
func genericSimple1[T any]() (a T, b T, c T) { return a, b, c } /* //@ diag("paramTypeCombine: func[T any]() (a T, b T, c T) could be replaced with func[T any]() (a, b, c T)") */

/*! func[T any](a T, b T, c T) could be replaced with func[T any](a, b, c T) */
func genericSimple2[T any](a T, b T, c T) {} /* //@ diag("paramTypeCombine: func[T any](a T, b T, c T) could be replaced with func[T any](a, b, c T)") */

/*! func[T any, Y any](a T, b T, c int, d Y, e Y) could be replaced with func[T any, Y any](a, b T, c int, d, e Y) */
func genericMixed1[T any, Y any](a T, b T, c int, d Y, e Y) {} /* //@ diag("paramTypeCombine: func[T any, Y any](a T, b T, c int, d Y, e Y) could be replaced with func[T any, Y any](a, b T, c int, d, e Y)") */

/*! func[T any, Y any]() (a T, b T, c int, d Y, e Y) could be replaced with func[T any, Y any]() (a, b T, c int, d, e Y) */
func genericMixed2[T any, Y any]() (a T, b T, c int, d Y, e Y) { return a, b, c, d, e } /* //@ diag("paramTypeCombine: func[T any, Y any]() (a T, b T, c int, d Y, e Y) could be replaced with func[T any, Y any]() (a, b T, c int, d, e Y)") */

/*! func[T any](a T, b T, c int, d int32, e int32) (f int64, g int64, h T, k T) could be replaced with func[T any](a, b T, c int, d, e int32) (f, g int64, h, k T) */
func genericMixed3[T any](a T, b T, c int, d int32, e int32) (f int64, g int64, h T, k T) { /* //@ diag("paramTypeCombine: func[T any](a T, b T, c int, d int32, e int32) (f int64, g int64, h T, k T) could be replaced with func[T any](a, b T, c int, d, e int32) (f, g int64, h, k T)") */
	return f, g, h, k
}
