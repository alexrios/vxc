package checker_test

func boolSwitch(x, y int, v []int) {
	switch {
	case true:
	/*! 'case true' is duplicated */
	case true: //@ diag(`dupCase: 'case true' is duplicated`) diag("commentFormatting: put a space between `//` and comment text")
	}

	switch true { //@ diag(`switchTrue: replace 'switch true {}' with 'switch {}'`) diag("commentFormatting: put a space between `//` and comment text")
	/*! 'case true' is duplicated */
	case true, true: //@ diag(`dupCase: 'case true' is duplicated`) diag("commentFormatting: put a space between `//` and comment text")
	}

	switch {
	case x > 1:
	case y > 1:
	case x > 2:
	/*! 'case y > 1' is duplicated */
	case y > 1: //@ diag(`dupCase: 'case y > 1' is duplicated`) diag("commentFormatting: put a space between `//` and comment text")
	}

	switch true { //@ diag(`switchTrue: replace 'switch true {}' with 'switch {}'`) diag("commentFormatting: put a space between `//` and comment text")
	/*! 'case x > v[0]' is duplicated */
	case x > v[0], x > v[1], x > v[2], x > v[0], x > v[4]: //@ diag(`dupCase: 'case x > v[0]' is duplicated`) diag("commentFormatting: put a space between `//` and comment text")
	/*! 'case x > v[1]' is duplicated */
	case x > v[1]: //@ diag(`dupCase: 'case x > v[1]' is duplicated`) diag("commentFormatting: put a space between `//` and comment text")
	}
}

func intSwitch(x, y int, v []int) {
	switch x + 1 {
	case y:
	case v[0]:
	/*! 'case v[2]' is duplicated */
	case v[1], v[2], v[3], v[2]: //@ diag(`dupCase: 'case v[2]' is duplicated`) diag("commentFormatting: put a space between `//` and comment text")
	}

	switch 10 {
	case x + y + v[0]:
	case x + y + v[1]:
	/*! 'case x + y + v[0]' is duplicated */
	case x + y + v[0]: //@ diag(`dupCase: 'case x + y + v[0]' is duplicated`) diag("commentFormatting: put a space between `//` and comment text")
	case x + y + v[2]:
	}
}

func structSwitch() {
	type point struct{ x, y int }

	switch (point{}) {
	case point{1, 2}:
	case point{2, 1}:
	case point{3, 3}:
	/*! 'case point{1, 2}' is duplicated */
	/*! 'case point{2, 1}' is duplicated */
	case point{0, 0}, point{1, 2}, point{2, 1}: //@ diag(`dupCase: 'case point{1, 2}' is duplicated`) diag(`dupCase: 'case point{2, 1}' is duplicated`) diag("commentFormatting: put a space between `//` and comment text")
	default:
	}
}

func dupSelect(ch chan int) {
	select {
	case <-ch:
	/*! 'case <-ch' is duplicated */
	case <-ch: //@ diag(`dupCase: 'case <-ch' is duplicated`) diag("commentFormatting: put a space between `//` and comment text")
	}

	select {
	case ch <- 1:
	/*! 'case ch <- 1' is duplicated */
	case ch <- 1: //@ diag(`dupCase: 'case ch <- 1' is duplicated`) diag("commentFormatting: put a space between `//` and comment text")
	}

	for {
		select {
		case ch <- 1 + 2:
		/*! 'case ch <- 1 + 2' is duplicated */
		case ch <- 1 + 2: //@ diag(`dupCase: 'case ch <- 1 + 2' is duplicated`) diag("commentFormatting: put a space between `//` and comment text")
		}
	}
}
