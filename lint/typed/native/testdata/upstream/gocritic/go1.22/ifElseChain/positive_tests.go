package checker_test

func suggestSwitch() {
	cond1 := true
	cond2 := true
	cond3 := true

	/*! rewrite if-else to switch statement */
	if cond1 { //@ diag(`ifElseChain: rewrite if-else to switch statement`) diag("commentFormatting: put a space between `//` and comment text")
	} else if cond2 { //@ diag(`dupBranchBody: both branches in if statement have same body`) diag("commentFormatting: put a space between `//` and comment text")
	} else {
	}

	/*! rewrite if-else to switch statement */
	if cond1 { //@ diag(`ifElseChain: rewrite if-else to switch statement`) diag("commentFormatting: put a space between `//` and comment text")
	} else if cond2 {
	} else if cond3 {
	}

	/*! rewrite if-else to switch statement */
	if cond1 { //@ diag(`ifElseChain: rewrite if-else to switch statement`) diag("commentFormatting: put a space between `//` and comment text")
	} else if cond2 {
	} else if cond3 { //@ diag(`dupBranchBody: both branches in if statement have same body`) diag("commentFormatting: put a space between `//` and comment text")
	} else {
	}

	/*! rewrite if-else to switch statement */
	if cond1 { //@ diag(`ifElseChain: rewrite if-else to switch statement`) diag("commentFormatting: put a space between `//` and comment text")
	} else if cond2 {
		if cond3 {
		}

		/*! rewrite if-else to switch statement */
		if cond1 { //@ diag(`ifElseChain: rewrite if-else to switch statement`) diag("commentFormatting: put a space between `//` and comment text")
		} else if cond2 {
		} else if cond3 { //@ diag(`dupBranchBody: both branches in if statement have same body`) diag("commentFormatting: put a space between `//` and comment text")
		} else {
		}
	} else {
		/*! rewrite if-else to switch statement */
		if cond1 { //@ diag(`ifElseChain: rewrite if-else to switch statement`) diag("commentFormatting: put a space between `//` and comment text")
		} else if cond2 { //@ diag(`dupBranchBody: both branches in if statement have same body`) diag("commentFormatting: put a space between `//` and comment text")
		} else {
		}
	}
}

func describeInt(x int) string {
	/*! rewrite if-else to switch statement */
	if x == 0 { //@ diag(`ifElseChain: rewrite if-else to switch statement`) diag("commentFormatting: put a space between `//` and comment text")
		return "zero"
	} else if x < 0 {
		return "negative"
	} else {
		return "positive"
	}
}
