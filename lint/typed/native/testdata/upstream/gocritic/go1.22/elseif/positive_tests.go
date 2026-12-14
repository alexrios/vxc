package checker_test

func shouldWarn() {
	var cond1, cond2 bool

	if cond1 {
		/*! can replace 'else {if cond {}}' with 'else if cond {}' */
	} else { //@ diag(`elseif: can replace 'else {if cond {}}' with 'else if cond {}'`) diag("commentFormatting: put a space between `//` and comment text")
		if cond2 {
			println(123)
		}
	}

	if cond1 {
	} else {
		if cond2 {
			/*! can replace 'else {if cond {}}' with 'else if cond {}' */
		} else { //@ diag(`elseif: can replace 'else {if cond {}}' with 'else if cond {}'`) diag("commentFormatting: put a space between `//` and comment text")
			if cond1 {
			}
		}
	}
}
