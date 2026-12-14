package checker_test

/*! put a space between `//` and comment text */
//this is a comment without leading space //@ diag("commentFormatting: put a space between `//` and comment text")

/*! put a space between `//` and comment text */
//nolinto //@ diag("commentFormatting: put a space between `//` and comment text")

/*! put a space between `//` and comment text */
//no inspection //@ diag("commentFormatting: put a space between `//` and comment text")

/*! put a space between `//` and comment text */
//no inspection something //@ diag("commentFormatting: put a space between `//` and comment text")

func f1() {
	/*! put a space between `//` and comment text */
	//block with //@ diag("commentFormatting: put a space between `//` and comment text")
	//several lines
	//without leading space
}

var (
	/*! put a space between `//` and comment text */
	//only several //@ diag("commentFormatting: put a space between `//` and comment text")
	//lines don't follow
	// the convention
	x = 10
)
