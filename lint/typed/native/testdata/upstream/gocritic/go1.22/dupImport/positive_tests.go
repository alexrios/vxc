package checker_test

/*! package is imported 3 times under different aliases on lines 4, 8 and 10 */
import printing "fmt" //@ diag("dupImport: package is imported 3 times under different aliases on lines 4, 8 and 10") diag("commentFormatting: put a space between `//` and comment text")

import (
	/*! package is imported 3 times under different aliases on lines 4, 8 and 10 */
	"fmt" //@ diag("dupImport: package is imported 3 times under different aliases on lines 4, 8 and 10") diag("commentFormatting: put a space between `//` and comment text")
	/*! package is imported 3 times under different aliases on lines 4, 8 and 10 */
	print "fmt" //@ diag("dupImport: package is imported 3 times under different aliases on lines 4, 8 and 10") diag("commentFormatting: put a space between `//` and comment text")
)

func positiveHelloworld() {
	fmt.Println("Hello")
	print.Println("Shiny")
	printing.Println("World")
}
