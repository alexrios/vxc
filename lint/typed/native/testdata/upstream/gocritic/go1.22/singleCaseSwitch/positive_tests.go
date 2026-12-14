package checker_test

func intValue(x interface{}) int {
	/*! should rewrite switch statement to if statement */
	switch x := x.(type) { //@ diag(`singleCaseSwitch: should rewrite switch statement to if statement`) diag("commentFormatting: put a space between `//` and comment text")
	case int:
		return x
	}

	/*! should rewrite switch statement to if statement */
	switch x := x.(type) { //@ diag(`singleCaseSwitch: should rewrite switch statement to if statement`) diag("commentFormatting: put a space between `//` and comment text")
	case int:
		/*! should rewrite switch statement to if statement */
		switch x := interface{}(x).(type) { //@ diag(`singleCaseSwitch: should rewrite switch statement to if statement`) diag("commentFormatting: put a space between `//` and comment text")
		case int:
			println(x)
		}
	}

	return 0
}

func switchDefault(x interface{}) {
	/*! found switch with default case only */
	switch x.(type) { //@ diag(`singleCaseSwitch: found switch with default case only`) diag("commentFormatting: put a space between `//` and comment text")
	default:
	}

	/*! found switch with default case only */
	switch { //@ diag(`singleCaseSwitch: found switch with default case only`) diag("commentFormatting: put a space between `//` and comment text")
	default:
	}

	/*! found switch with default case only */
	switch { //@ diag(`singleCaseSwitch: found switch with default case only`) diag("commentFormatting: put a space between `//` and comment text")
	default:
		println(x)
		for {
			break
		}
	}

	/*! found switch with default case only */
	switch x := x.(type) { //@ diag(`singleCaseSwitch: found switch with default case only`) diag("commentFormatting: put a space between `//` and comment text")
	default:
		/*! should rewrite switch statement to if statement */
		switch x { //@ diag(`singleCaseSwitch: should rewrite switch statement to if statement`) diag("commentFormatting: put a space between `//` and comment text")
		case 1:
		}
	}

	/*! found switch with default case only */
	switch x := x.(type) { //@ diag(`singleCaseSwitch: found switch with default case only`) diag("commentFormatting: put a space between `//` and comment text")
	default:
		/*! should rewrite switch statement to if statement */
		switch d := x.(type) { //@ diag(`singleCaseSwitch: should rewrite switch statement to if statement`) diag("commentFormatting: put a space between `//` and comment text")
		case int:
			println(d)
		}
	}

	/*! found switch with default case only */
	switch x := x.(type) { //@ diag(`singleCaseSwitch: found switch with default case only`) diag("commentFormatting: put a space between `//` and comment text")
	default:
		switch x {
		case 1:
		case 2:
		}
	}
}

func switchWithOneCase(x int) {
	/*! should rewrite switch statement to if statement */
	switch x { //@ diag(`singleCaseSwitch: should rewrite switch statement to if statement`) diag("commentFormatting: put a space between `//` and comment text")
	case 1:
	}

	/*! should rewrite switch statement to if statement */
	switch { //@ diag(`singleCaseSwitch: should rewrite switch statement to if statement`) diag("commentFormatting: put a space between `//` and comment text")
	case true:
	}

	/*! should rewrite switch statement to if statement */
	switch x == 1 { //@ diag(`singleCaseSwitch: should rewrite switch statement to if statement`) diag("commentFormatting: put a space between `//` and comment text")
	case true:
	}

	/*! should rewrite switch statement to if statement */
	switch interface{}(x).(type) { //@ diag(`singleCaseSwitch: should rewrite switch statement to if statement`) diag("commentFormatting: put a space between `//` and comment text")
	case int32:
	}

	/*! should rewrite switch statement to if statement */
	switch x { //@ diag(`singleCaseSwitch: should rewrite switch statement to if statement`) diag("commentFormatting: put a space between `//` and comment text")
	case 1:
		/*! should rewrite switch statement to if statement */
		switch x { //@ diag(`singleCaseSwitch: should rewrite switch statement to if statement`) diag("commentFormatting: put a space between `//` and comment text")
		case 2:
		}
	}

	/*! should rewrite switch statement to if statement */
	switch x { //@ diag(`singleCaseSwitch: should rewrite switch statement to if statement`) diag("commentFormatting: put a space between `//` and comment text")
	case 1:
		switch x {
		case 2:
		case 3:
		}
	}
}

func badCaseWithBreak(x, y int) {
	/*! should rewrite switch statement to if statement */
	switch x { //@ diag(`singleCaseSwitch: should rewrite switch statement to if statement`) diag("commentFormatting: put a space between `//` and comment text")
	case 0:
		println(x)
		for {
			break
		}
	}

	/*! should rewrite switch statement to if statement */
	switch x { //@ diag(`singleCaseSwitch: should rewrite switch statement to if statement`) diag("commentFormatting: put a space between `//` and comment text")
	case 0:
		println(x)
		switch y {
		case 2:
			break
		}
	}

	/*! should rewrite switch statement to if statement */
	switch x { //@ diag(`singleCaseSwitch: should rewrite switch statement to if statement`) diag("commentFormatting: put a space between `//` and comment text")
	case 0:
		println(x)
		switch y {
		case 2:
			break
		case 1:
			break
		}
	}
}

func badCaseWithRange(a []string) {
	/*! should rewrite switch statement to if statement */
	switch true { //@ diag(`singleCaseSwitch: should rewrite switch statement to if statement`) diag(`switchTrue: replace 'switch true {}' with 'switch {}'`) diag("commentFormatting: put a space between `//` and comment text")
	case true:
		for range a {
		}
	}

	/*! should rewrite switch statement to if statement */
	switch x := interface{}(a).(type) { //@ diag(`singleCaseSwitch: should rewrite switch statement to if statement`) diag("commentFormatting: put a space between `//` and comment text")
	case uint:
		for range a {
			println(x)
		}
	}

	/*! should rewrite switch statement to if statement */
	switch a[0] { //@ diag(`singleCaseSwitch: should rewrite switch statement to if statement`) diag("commentFormatting: put a space between `//` and comment text")
	case "2":
		for range a {
			println(a)
		}
	}

	for i := range a {
		/*! should rewrite switch statement to if statement */
		switch i { //@ diag(`singleCaseSwitch: should rewrite switch statement to if statement`) diag("commentFormatting: put a space between `//` and comment text")
		case 1:
		}
	}

	for i := range a {
		/*! found switch with default case only */
		switch i { //@ diag(`singleCaseSwitch: found switch with default case only`) diag("commentFormatting: put a space between `//` and comment text")
		default:
		}
	}
}

func badCaseWithSelect(ch chan string) {
	/*! should rewrite switch statement to if statement */
	switch { //@ diag(`singleCaseSwitch: should rewrite switch statement to if statement`) diag("commentFormatting: put a space between `//` and comment text")
	case true:
		select {
		case <-ch:
		}
	}

	/*! should rewrite switch statement to if statement */
	switch x := interface{}(0).(type) { //@ diag(`singleCaseSwitch: should rewrite switch statement to if statement`) diag("commentFormatting: put a space between `//` and comment text")
	case string:
		select {
		case ch <- x:
		}
	}

	/*! should rewrite switch statement to if statement */
	switch <-ch { //@ diag(`singleCaseSwitch: should rewrite switch statement to if statement`) diag("commentFormatting: put a space between `//` and comment text")
	case "1":
		select {
		case ch <- "1":
		}
	}

	/*! found switch with default case only */
	switch { //@ diag(`singleCaseSwitch: found switch with default case only`) diag("commentFormatting: put a space between `//` and comment text")
	default:
		select {
		default:
		}
	}

	select {
	case <-ch:
		/*! found switch with default case only */
		switch { //@ diag(`singleCaseSwitch: found switch with default case only`) diag("commentFormatting: put a space between `//` and comment text")
		default:
		}
	default:
		/*! should rewrite switch statement to if statement */
		switch { //@ diag(`singleCaseSwitch: should rewrite switch statement to if statement`) diag("commentFormatting: put a space between `//` and comment text")
		case true:
		}
	}

	select {
	default:
		/*! should rewrite switch statement to if statement */
		switch xx := interface{}(ch).(type) { //@ diag(`singleCaseSwitch: should rewrite switch statement to if statement`) diag("commentFormatting: put a space between `//` and comment text")
		case int:
			println(xx)
		}
	}

	select {
	case ch <- "2":
		/*! should rewrite switch statement to if statement */
		switch <-ch { //@ diag(`singleCaseSwitch: should rewrite switch statement to if statement`) diag("commentFormatting: put a space between `//` and comment text")
		case "1":
		}
	}
}
