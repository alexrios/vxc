package checker_test

/*! shadowing of predeclared identifier: len */
/*! shadowing of predeclared identifier: cap */
/*! shadowing of predeclared identifier: complex64 */
func warnParams(len int, cap string) (complex64 complex128) { /* //@ diag("builtinShadow: shadowing of predeclared identifier: len") diag("builtinShadow: shadowing of predeclared identifier: cap") diag("builtinShadow: shadowing of predeclared identifier: complex64") */
	return 0
}

type shadower struct{}

/*! shadowing of predeclared identifier: bool */
func (bool shadower) shadowThem() {} /* //@ diag("builtinShadow: shadowing of predeclared identifier: bool") */

func genDeclShadow() {
	/*! shadowing of predeclared identifier: byte */
	var byte = 1 /* //@ diag("builtinShadow: shadowing of predeclared identifier: byte") */
	var (
		/*! shadowing of predeclared identifier: true */
		true = false /* //@ diag("builtinShadow: shadowing of predeclared identifier: true") */
		/*! shadowing of predeclared identifier: false */
		false = 10 /* //@ diag("builtinShadow: shadowing of predeclared identifier: false") */
	)
	/*! shadowing of predeclared identifier: error */
	const error = "error" /* //@ diag("builtinShadow: shadowing of predeclared identifier: error") */
	const (
		/*! shadowing of predeclared identifier: float32 */
		float32 = 32 /* //@ diag("builtinShadow: shadowing of predeclared identifier: float32") */
		/*! shadowing of predeclared identifier: float64 */
		float64 = 64 /* //@ diag("builtinShadow: shadowing of predeclared identifier: float64") */
	)

	_ = byte
	_ = true
	_ = false
}

func assigningToBuiltinIdentifiers() {
	// Types:
	/*! shadowing of predeclared identifier: bool */
	bool := "1" /* //@ diag("builtinShadow: shadowing of predeclared identifier: bool") */
	_ = bool

	/*! shadowing of predeclared identifier: byte */
	byte := "1" /* //@ diag("builtinShadow: shadowing of predeclared identifier: byte") */
	_ = byte

	/*! shadowing of predeclared identifier: complex64 */
	complex64 := "1" /* //@ diag("builtinShadow: shadowing of predeclared identifier: complex64") */
	_ = complex64

	/*! shadowing of predeclared identifier: complex128 */
	complex128 := "1" /* //@ diag("builtinShadow: shadowing of predeclared identifier: complex128") */
	_ = complex128

	/*! shadowing of predeclared identifier: error */
	error := "1" /* //@ diag("builtinShadow: shadowing of predeclared identifier: error") */
	_ = error

	/*! shadowing of predeclared identifier: float32 */
	float32 := "1" /* //@ diag("builtinShadow: shadowing of predeclared identifier: float32") */
	_ = float32

	/*! shadowing of predeclared identifier: float64 */
	float64 := "1" /* //@ diag("builtinShadow: shadowing of predeclared identifier: float64") */
	_ = float64

	/*! shadowing of predeclared identifier: int */
	int := "1" /* //@ diag("builtinShadow: shadowing of predeclared identifier: int") */
	_ = int

	/*! shadowing of predeclared identifier: int8 */
	int8 := "1" /* //@ diag("builtinShadow: shadowing of predeclared identifier: int8") */
	_ = int8

	/*! shadowing of predeclared identifier: int16 */
	int16 := "1" /* //@ diag("builtinShadow: shadowing of predeclared identifier: int16") */
	_ = int16

	/*! shadowing of predeclared identifier: int32 */
	int32 := "1" /* //@ diag("builtinShadow: shadowing of predeclared identifier: int32") */
	_ = int32

	/*! shadowing of predeclared identifier: int64 */
	int64 := "1" /* //@ diag("builtinShadow: shadowing of predeclared identifier: int64") */
	_ = int64

	/*! shadowing of predeclared identifier: rune */
	rune := 10 /* //@ diag("builtinShadow: shadowing of predeclared identifier: rune") */
	_ = rune

	/*! shadowing of predeclared identifier: string */
	string := 10 /* //@ diag("builtinShadow: shadowing of predeclared identifier: string") */
	_ = string

	/*! shadowing of predeclared identifier: uint */
	uint := "1" /* //@ diag("builtinShadow: shadowing of predeclared identifier: uint") */
	_ = uint

	/*! shadowing of predeclared identifier: uint8 */
	uint8 := "1" /* //@ diag("builtinShadow: shadowing of predeclared identifier: uint8") */
	_ = uint8

	/*! shadowing of predeclared identifier: uint16 */
	uint16 := "1" /* //@ diag("builtinShadow: shadowing of predeclared identifier: uint16") */
	_ = uint16

	/*! shadowing of predeclared identifier: uint32 */
	uint32 := "1" /* //@ diag("builtinShadow: shadowing of predeclared identifier: uint32") */
	_ = uint32

	/*! shadowing of predeclared identifier: uint64 */
	uint64 := "1" /* //@ diag("builtinShadow: shadowing of predeclared identifier: uint64") */
	_ = uint64

	/*! shadowing of predeclared identifier: uintptr */
	uintptr := "1" /* //@ diag("builtinShadow: shadowing of predeclared identifier: uintptr") */
	_ = uintptr

	// Constants:
	/*! shadowing of predeclared identifier: true */
	true := "1" /* //@ diag("builtinShadow: shadowing of predeclared identifier: true") */
	_ = true

	/*! shadowing of predeclared identifier: false */
	false := "1" /* //@ diag("builtinShadow: shadowing of predeclared identifier: false") */
	_ = false

	/*! shadowing of predeclared identifier: iota */
	iota := "1" /* //@ diag("builtinShadow: shadowing of predeclared identifier: iota") */
	_ = iota

	// Zero value:
	/*! shadowing of predeclared identifier: nil */
	nil := "1" /* //@ diag("builtinShadow: shadowing of predeclared identifier: nil") */
	_ = nil

	// Functions:
	/*! shadowing of predeclared identifier: append */
	append := 1 /* //@ diag("builtinShadow: shadowing of predeclared identifier: append") */
	_ = append

	/*! shadowing of predeclared identifier: cap */
	cap := 1 /* //@ diag("builtinShadow: shadowing of predeclared identifier: cap") */
	_ = cap

	/*! shadowing of predeclared identifier: close */
	close := 1 /* //@ diag("builtinShadow: shadowing of predeclared identifier: close") */
	_ = close

	/*! shadowing of predeclared identifier: complex */
	complex := 1 /* //@ diag("builtinShadow: shadowing of predeclared identifier: complex") */
	_ = complex

	/*! shadowing of predeclared identifier: copy */
	copy := 1 /* //@ diag("builtinShadow: shadowing of predeclared identifier: copy") */
	_ = copy

	/*! shadowing of predeclared identifier: delete */
	delete := 1 /* //@ diag("builtinShadow: shadowing of predeclared identifier: delete") */
	_ = delete

	/*! shadowing of predeclared identifier: imag */
	imag := 1 /* //@ diag("builtinShadow: shadowing of predeclared identifier: imag") */
	_ = imag

	/*! shadowing of predeclared identifier: len */
	len := 1 /* //@ diag("builtinShadow: shadowing of predeclared identifier: len") */
	_ = len

	/*! shadowing of predeclared identifier: make */
	make := 1 /* //@ diag("builtinShadow: shadowing of predeclared identifier: make") */
	_ = make

	/*! shadowing of predeclared identifier: new */
	new := 1 /* //@ diag("builtinShadow: shadowing of predeclared identifier: new") */
	_ = new

	/*! shadowing of predeclared identifier: panic */
	panic := 1 /* //@ diag("builtinShadow: shadowing of predeclared identifier: panic") */
	_ = panic

	/*! shadowing of predeclared identifier: print */
	print := 1 /* //@ diag("builtinShadow: shadowing of predeclared identifier: print") */
	_ = print

	/*! shadowing of predeclared identifier: println */
	println := 1 /* //@ diag("builtinShadow: shadowing of predeclared identifier: println") */
	_ = println

	/*! shadowing of predeclared identifier: real */
	real := 1 /* //@ diag("builtinShadow: shadowing of predeclared identifier: real") */
	_ = real

	/*! shadowing of predeclared identifier: recover */
	recover := 1 /* //@ diag("builtinShadow: shadowing of predeclared identifier: recover") */
	_ = recover
}
