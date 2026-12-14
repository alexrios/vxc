package checker_test

func simpleIf() {
	if true {
	}
}

func balanced() {
	if true {
		if true {
			println("1")
		}
	} else {
		if false {
			println("2")
		}
	}
}

func properElseIf() {
	var cond1, cond2 bool

	if cond1 {
	} else if cond2 {
		if cond2 {
		} else if cond1 {
		}
	}

	if cond1 { //@ diag(`ifElseChain: rewrite if-else to switch statement`) diag("commentFormatting: put a space between `//` and comment text")
	} else if cond2 {
	} else if cond1 {
	}
}

func complexElseBody() {
	if true {
	} else {
		// Body of more than 1 statement.
		if false {
		}
		if true {
		}
	}
}

func elseElse() {
	if true {
	} else {
		if true { //@ diag(`dupBranchBody: both branches in if statement have same body`) diag("commentFormatting: put a space between `//` and comment text")
		} else {
		}
	}
}

func withInitClause() {
	if true {

	} else {
		if x := 0; x == 5 {

		}
	}
}
