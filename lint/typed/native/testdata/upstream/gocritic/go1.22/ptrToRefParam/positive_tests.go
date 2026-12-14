package checker_test

/*! consider `m' to be of non-pointer type */
/*! consider `k' to be of non-pointer type */
func f1(m *map[int]string) (k *chan float64) { /* //@ diag("ptrToRefParam: consider `m' to be of non-pointer type") diag("ptrToRefParam: consider `k' to be of non-pointer type") */
	return nil
}

/*! consider `ch' to be of non-pointer type */
func f2(ch *chan string) {} /* //@ diag("ptrToRefParam: consider `ch' to be of non-pointer type") */

/*! consider `m' to be of non-pointer type */
func f3(a int, m *map[int]string, s string) {} /* //@ diag("ptrToRefParam: consider `m' to be of non-pointer type") */

/*! consider `ch' to be of non-pointer type */
func f4(slice *[]string) (ch *chan *int) { /* //@ diag("ptrToRefParam: consider `ch' to be of non-pointer type") */
	return nil
}

/*! consider `a' to be of non-pointer type */
/*! consider `b' to be of non-pointer type */
/*! consider to make non-pointer type for `*chan *int` */
func f5(a, b *chan string) *chan *int { /* //@ diag("ptrToRefParam: consider `a' to be of non-pointer type") diag("ptrToRefParam: consider `b' to be of non-pointer type") diag("ptrToRefParam: consider to make non-pointer type for `*chan *int`") */
	return nil
}

/*! consider `a' to be of non-pointer type */
/*! consider `b' to be of non-pointer type */
func f6(c int, a, b *chan string) {} /* //@ diag("ptrToRefParam: consider `a' to be of non-pointer type") diag("ptrToRefParam: consider `b' to be of non-pointer type") */

/*! consider `a' to be of non-pointer type */
/*! consider `b' to be of non-pointer type */
func f7() (a, b *chan string) { /* //@ diag("ptrToRefParam: consider `a' to be of non-pointer type") diag("ptrToRefParam: consider `b' to be of non-pointer type") */
	return nil, nil
}

/*! consider `a' to be of non-pointer type */
/*! consider `b' to be of non-pointer type */
func f8(a, b *interface{}) {} /* //@ diag("ptrToRefParam: consider `a' to be of non-pointer type") diag("ptrToRefParam: consider `b' to be of non-pointer type") */

/*! consider `a' to be of non-pointer type */
/*! consider `b' to be of non-pointer type */
func f9() (a, b *interface{}) { /* //@ diag("ptrToRefParam: consider `a' to be of non-pointer type") diag("ptrToRefParam: consider `b' to be of non-pointer type") */
	return nil, nil
}

type myInterface interface {
	f()
}

/*! consider `a' to be of non-pointer type */
/*! consider `b' to be of non-pointer type */
func f10(a, b *myInterface) {} /* //@ diag("ptrToRefParam: consider `a' to be of non-pointer type") diag("ptrToRefParam: consider `b' to be of non-pointer type") */

/*! consider `a' to be of non-pointer type */
/*! consider `b' to be of non-pointer type */
func f11() (a, b *myInterface) { /* //@ diag("ptrToRefParam: consider `a' to be of non-pointer type") diag("ptrToRefParam: consider `b' to be of non-pointer type") */
	return nil, nil
}

type iface myInterface

/*! consider to make non-pointer type for `*iface` */
func underlyingIface(*iface) {} /* //@ diag("ptrToRefParam: consider to make non-pointer type for `*iface`") */
