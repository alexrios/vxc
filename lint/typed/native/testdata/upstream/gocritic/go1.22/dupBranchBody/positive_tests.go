package checker_test

func duplicatedIfBranches(cond1, cond2 bool) {
	/*! both branches in if statement have same body */
	if cond1 { //@ diag(`dupBranchBody: both branches in if statement have same body`) diag("commentFormatting: put a space between `//` and comment text")
		println("cond=true")
	} else {
		println("cond=true")
	}

	if cond1 { //@ diag(`ifElseChain: rewrite if-else to switch statement`) diag("commentFormatting: put a space between `//` and comment text")
		println(1)
		/*! both branches in if statement have same body */
	} else if cond2 { //@ diag(`dupBranchBody: both branches in if statement have same body`) diag("commentFormatting: put a space between `//` and comment text")
		println(1)
	} else {
		println(1)
	}
}
