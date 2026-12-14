package checker_test

type pair struct {
	first  int
	second int
}

func fieldSwap(p *pair) {
	/*! can re-write as `p.first, p.second = p.second, p.first` */
	tmp := p.first //@ diag("valSwap: can re-write as `p.first, p.second = p.second, p.first`") diag("commentFormatting: put a space between `//` and comment text")
	p.first = p.second
	p.second = tmp
}

func varSwap(x, y int) {
	/*! can re-write as `x, y = y, x` */
	tmp := x //@ diag("valSwap: can re-write as `x, y = y, x`") diag("commentFormatting: put a space between `//` and comment text")
	x = y
	y = tmp
}

func pointersSwap1(x, y *int) {
	/*! can re-write as `*x, *y = *y, *x` */
	tmp := *x //@ diag("valSwap: can re-write as `*x, *y = *y, *x`") diag("commentFormatting: put a space between `//` and comment text")
	*x = *y
	*y = tmp
}

func pointersSwap2(x, y *int) {
	/*! can re-write as `*y, *x = *x, *y` */
	tmp := *y //@ diag("valSwap: can re-write as `*y, *x = *x, *y`") diag("commentFormatting: put a space between `//` and comment text")
	*y = *x
	*x = tmp
}
