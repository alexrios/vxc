package checker_test

/*! could simplify [](func()) to []func() */
func badReturn() [](func()) { /* //@ diag("typeUnparen: could simplify [](func()) to []func()") */
	return nil
}

/*! could simplify [](func([](func()))) to []func([]func()) */
func veryBadReturn() [](func([](func()))) { /* //@ diag("typeUnparen: could simplify [](func([](func()))) to []func([]func())") */
	return nil
}

/*! could simplify [](func()) to []func() */
var _ [](func()) /* //@ diag("typeUnparen: could simplify [](func()) to []func()") */

/*! could simplify [5](*int) to [5]*int */
var _ [5](*int) /* //@ diag("typeUnparen: could simplify [5](*int) to [5]*int") */

/*! could simplify [](func()) to []func() */
var _ [](func()) /* //@ diag("typeUnparen: could simplify [](func()) to []func()") */

var (
	_ int
	/*! could simplify [5](*int) to [5]*int */
	_ [5](*int) /* //@ diag("typeUnparen: could simplify [5](*int) to [5]*int") */
	/*! could simplify [](func()) to []func() */
	_ [](func()) /* //@ diag("typeUnparen: could simplify [](func()) to []func()") */
)

/*! could simplify (int) to int */
const _ (int) = 5 /* //@ diag("typeUnparen: could simplify (int) to int") */

/*! could simplify (int) to int */
type _ (int) /* //@ diag("typeUnparen: could simplify (int) to int") */

type myStruct1 struct {
	/*! could simplify (int) to int */
	x (int) /* //@ diag("typeUnparen: could simplify (int) to int") */

	/*! could simplify (int64) to int64 */
	y (int64) /* //@ diag("typeUnparen: could simplify (int64) to int64") */
}

/*! could simplify (struct{...}) to struct{...} */
type myStruct2 (struct { /* //@ diag("typeUnparen: could simplify (struct{...}) to struct{...}") */
	/*! could simplify (***(int)) to ***int */
	x (***(int)) /* //@ diag("typeUnparen: could simplify (***(int)) to ***int") */
})

type myInterface1 interface {
	/*! could simplify [](int) to []int */
	foo([](int)) /* //@ diag("typeUnparen: could simplify [](int) to []int") */

	/*! could simplify [](func() string) to []func() string */
	bar() [](func() string) /* //@ diag("typeUnparen: could simplify [](func() string) to []func() string") */
}

func myFunc1() {
	func() {
		type localType1 struct {
			/*! could simplify ([]complex128) to []complex128 */
			x ([]complex128) /* //@ diag("typeUnparen: could simplify ([]complex128) to []complex128") */
		}

		_ = struct {
			/*! could simplify (struct{...}) to struct{...} */
			_ struct{ x (struct{}) } /* //@ diag("typeUnparen: could simplify (struct{...}) to struct{...}") */
			_ struct {
				/*! could simplify (struct{...}) to struct{...} */
				y (struct { /* //@ diag("typeUnparen: could simplify (struct{...}) to struct{...}") */
					/*! could simplify (struct{...}) to struct{...} */
					_ (struct{}) /* //@ diag("typeUnparen: could simplify (struct{...}) to struct{...}") */
				})
			}

			/*! could simplify (struct{...}) to struct{...} */
			_ (struct { /* //@ diag("typeUnparen: could simplify (struct{...}) to struct{...}") */
				x int
				y int
			})
		}{}
	}()

	/*! could simplify (interface{...}) to interface{...} */
	var _ (interface{}) /* //@ diag("typeUnparen: could simplify (interface{...}) to interface{...}") */

	/*! could simplify (int) to int */
	type localType2 (int) /* //@ diag("typeUnparen: could simplify (int) to int") */

	const (
		/*! could simplify (int) to int */
		localConst1 (int) = 1 /* //@ diag("typeUnparen: could simplify (int) to int") */
		/*! could simplify (string) to string */
		localConst2 (string) = "1" /* //@ diag("typeUnparen: could simplify (string) to string") */
	)

	var (
		/*! could simplify (int) to int */
		localVar1 (int) = 1 /* //@ diag("typeUnparen: could simplify (int) to int") */
		/*! could simplify (string) to string */
		localVar2 (string) = "1" /* //@ diag("typeUnparen: could simplify (string) to string") */
	)

	_ = localVar1
	_ = localVar2
}

/*! could simplify map[(string)](string) to map[string]string */
type mapType1 map[(string)](string) /* //@ diag("typeUnparen: could simplify map[(string)](string) to map[string]string") */

/*! could simplify map[[5][5](string)]map[(string)](string) to map[[5][5]string]map[string]string */
type mapType2 map[[5][5](string)]map[(string)](string) /* //@ diag("typeUnparen: could simplify map[[5][5](string)]map[(string)](string) to map[[5][5]string]map[string]string") */

/*! could simplify [4](*int) to [4]*int */
var _ = [4](*int){} /* //@ diag("typeUnparen: could simplify [4](*int) to [4]*int") */

/*! could simplify func() [](func()) to func() []func() */
var _ = func() [](func()) { return nil } /* //@ diag("typeUnparen: could simplify func() [](func()) to func() []func()") */

var _ = []interface{}{
	/*! could simplify (complex64) to complex64 */
	struct{ x (complex64) }{}, /* //@ diag("typeUnparen: could simplify (complex64) to complex64") */

	func() {
		/*! could simplify (mapType1) to mapType1 */
		type T (mapType1) /* //@ diag("typeUnparen: could simplify (mapType1) to mapType1") */

		var (
			/*! could simplify [](interface{}) to []interface{} */
			_ = [](interface{}){} /* //@ diag("typeUnparen: could simplify [](interface{}) to []interface{}") */
		)
	},
}

/*! could simplify *(noopWriter) to *noopWriter */
var _ myWriter = (*(noopWriter))(nil) /* //@ diag("typeUnparen: could simplify *(noopWriter) to *noopWriter") */

func typeAssert(x interface{}) {
	/*! could simplify (int) to int */
	_ = x.((int)) /* //@ diag("typeUnparen: could simplify (int) to int") */

	/*! could simplify (*(int)) to *int */
	_ = x.((*(int))) /* //@ diag("typeUnparen: could simplify (*(int)) to *int") */

	/*! could simplify *(int) to *int */
	_ = x.(*(int)) /* //@ diag("typeUnparen: could simplify *(int) to *int") */
}

func newCall() {
	/*! could simplify (int) to int */
	_ = new((int)) /* //@ diag("typeUnparen: could simplify (int) to int") */

	/*! could simplify *(*(*(int))) to ***int */
	_ = new(*(*(*(int)))) /* //@ diag("typeUnparen: could simplify *(*(*(int))) to ***int") */
}

func makeCall() {
	/*! could simplify (map[int]int) to map[int]int */
	_ = make((map[int]int)) /* //@ diag("typeUnparen: could simplify (map[int]int) to map[int]int") */
}

func conversions() {
	/*! could simplify (int) to int */
	/*! could simplify (int32) to int32 */
	_ = int((int)((int32)(0))) /* //@ diag("typeUnparen: could simplify (int) to int") diag("typeUnparen: could simplify (int32) to int32") */

	/*! could simplify (int) to int */
	_ = (int)(1) /* //@ diag("typeUnparen: could simplify (int) to int") */

	/*! could simplify *(int) to *int */
	_ = (*(int))(nil) /* //@ diag("typeUnparen: could simplify *(int) to *int") */

	/*! could simplify *(*(int)) to **int */
	_ = (*(*(int)))(nil) /* //@ diag("typeUnparen: could simplify *(*(int)) to **int") */

	/*! could simplify ***(*(int)) to ****int */
	_ = (***(*(int)))(nil) /* //@ diag("typeUnparen: could simplify ***(*(int)) to ****int") */
}

func methodExpr() {
	/*! could simplify *(noopWriter) to *noopWriter */
	_ = (*(noopWriter)).myWrite /* //@ diag("typeUnparen: could simplify *(noopWriter) to *noopWriter") */
}

func chanType() {
	/*! could simplify (chan int) to chan int */
	_ = (chan int)(nil) /* //@ diag("typeUnparen: could simplify (chan int) to chan int") */

	/*! could simplify chan (int) to chan int */
	_ = make(chan (int)) /* //@ diag("typeUnparen: could simplify chan (int) to chan int") */

	/*! could simplify chan ([2](int)) to chan [2]int */
	_ = make(chan ([2](int))) /* //@ diag("typeUnparen: could simplify chan ([2](int)) to chan [2]int") */

	/*! could simplify chan (chan int) to chan chan int */
	_ = make(chan (chan int)) /* //@ diag("typeUnparen: could simplify chan (chan int) to chan chan int") */

	/*! could simplify chan (chan (int)) to chan chan int */
	_ = make(chan (chan (int))) /* //@ diag("typeUnparen: could simplify chan (chan (int)) to chan chan int") */

	/*! could simplify <-chan (int) to <-chan int */
	_ = make(<-chan (int)) /* //@ diag("typeUnparen: could simplify <-chan (int) to <-chan int") */

	/*! could simplify chan<- (int) to chan<- int */
	_ = make(chan<- (int)) /* //@ diag("typeUnparen: could simplify chan<- (int) to chan<- int") */
}
