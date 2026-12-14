package a

func overwrite() int {
	x := 1 //@ diag("ineffectual assignment to x")
	x = 2
	return x
}

func neverRead() int {
	y := 3 //@ diag("ineffectual assignment to y")
	y = 4
	return y
}

func branches(flag bool) int {
	z := 0
	if flag {
		z = 1 //@ diag("ineffectual assignment to z")
		z = 2
	} else {
		z = 3
	}
	return z
}

func loop(n int) int {
	total := 0
	for i := 0; i < n; i++ {
		total = i
	}
	return total
}

func switched(k int) int {
	r := 0
	switch k {
	case 1:
		r = 1
	default:
		r = 2 //@ diag("ineffectual assignment to r")
		r = 3
	}
	return r
}

func labelled() int {
	w := 0
outer:
	for {
		w = 1
		break outer
	}
	return w
}

func gotoed() int {
	g := 0
	goto end
end:
	g = 9
	return g
}

func closure() func() int {
	v := 0
	v = 5
	return func() int { return v }
}

func errs() error {
	err := error(nil)
	err = nil
	return err
}

func zeroInit() int {
	var q int
	q = 0
	return q
}
