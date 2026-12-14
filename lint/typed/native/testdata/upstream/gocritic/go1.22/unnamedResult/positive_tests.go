package checker_test

type foo struct{}

/*! consider giving a name to these results */
func (f *foo) f1() (float64, float64) { /* //@ diag("unnamedResult: consider giving a name to these results") */
	return 0, 0
}

/*! consider giving a name to these results */
func f2() (int, float64) { /* //@ diag("unnamedResult: consider giving a name to these results") */
	return 0, 0
}

/*! consider giving a name to these results */
func f3() (int, int, error) { /* //@ diag("unnamedResult: consider giving a name to these results") */
	return 0, 0, nil
}

/*! consider giving a name to these results */
func f4() (int, int, error) { /* //@ diag("unnamedResult: consider giving a name to these results") */
	return 0, 0, nil
}

/*! consider giving a name to these results */
func f5() (int, float32, bool) { /* //@ diag("unnamedResult: consider giving a name to these results") */
	return 0, 0, false
}

/*! consider giving a name to these results */
func f6() (bool, bool) { /* //@ diag("unnamedResult: consider giving a name to these results") */
	return false, false
}

/*! consider giving a name to these results */
func f7() (int, float32, *foo) { /* //@ diag("unnamedResult: consider giving a name to these results") */
	return 0, 0, nil
}

/*! consider giving a name to these results */
func (f *foo) f8() (bool, bool) { /* //@ diag("unnamedResult: consider giving a name to these results") */
	return false, false
}

/*! consider giving a name to these results */
func (f *foo) f9() (bool, func() int) { /* //@ diag("unnamedResult: consider giving a name to these results") */
	return false, nil
}

/*! consider giving a name to these results */
func f10() (int, int, float64, float64) { /* //@ diag("unnamedResult: consider giving a name to these results") */
	return 0, 0, 0, 0
}

/*! consider giving a name to these results */
func doubleError() (error, error) { /* //@ diag("unnamedResult: consider giving a name to these results") */
	return nil, nil
}

type namedInt int

type namedStruct struct{}

/*! consider giving a name to these results */
func named2ptr() (namedInt, *namedInt) { /* //@ diag("unnamedResult: consider giving a name to these results") */
	return 0, nil
}

/*! consider giving a name to these results */
func named2() (namedInt, namedInt) { /* //@ diag("unnamedResult: consider giving a name to these results") */
	return 0, 0
}

/*! consider giving a name to these results */
func named3() (namedInt, namedStruct, namedInt) { /* //@ diag("unnamedResult: consider giving a name to these results") */
	return 0, namedStruct{}, 0
}

/*! consider giving a name to these results */
func namedAndPrimitive() (namedInt, int) { /* //@ diag("unnamedResult: consider giving a name to these results") */
	return 0, 0
}
