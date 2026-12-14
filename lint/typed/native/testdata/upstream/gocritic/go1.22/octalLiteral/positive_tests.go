package checker_test

import (
	"io/fs"
	"log"
	"math"
	"os"
)

func calculateIntPair(x, y int) (int, int) {
	return x, y
}

func calculateManyArgs(x int, s string, y int) (int, string, int) {
	return x, s, y
}

func warningsCalc() {
	/*! use new octal literal style, 0o3 */
	var x = 03 //@ diag("octalLiteral: use new octal literal style, 0o3") diag("commentFormatting: put a space between `//` and comment text")
	_ = calculateInt(x)

	/*! use new octal literal style, 0o0 */
	_ = calculateInt(00) //@ diag("octalLiteral: use new octal literal style, 0o0") diag("commentFormatting: put a space between `//` and comment text")

	/*! use new octal literal style, 0o1 */
	_ = calculateInt(+01) //@ diag("octalLiteral: use new octal literal style, 0o1") diag("commentFormatting: put a space between `//` and comment text")

	/*! use new octal literal style, 0o1 */
	_ = calculateInt(-01) //@ diag("octalLiteral: use new octal literal style, 0o1") diag("commentFormatting: put a space between `//` and comment text")

	/*! use new octal literal style, 0o12 */
	_ = calculateInt(calculateInt(012)) //@ diag("octalLiteral: use new octal literal style, 0o12") diag("commentFormatting: put a space between `//` and comment text")

	/*! use new octal literal style, 0o1 */
	_, _ = calculateIntPair(01, 2) //@ diag("octalLiteral: use new octal literal style, 0o1") diag("commentFormatting: put a space between `//` and comment text")

	/*! use new octal literal style, 0o12 */
	_, _ = calculateIntPair(-1, -012) //@ diag("octalLiteral: use new octal literal style, 0o12") diag("commentFormatting: put a space between `//` and comment text")

	/*! use new octal literal style, 0o1 */
	/*! use new octal literal style, 0o2 */
	_, _ = calculateIntPair(01, 02) //@ diag("octalLiteral: use new octal literal style, 0o1") diag("octalLiteral: use new octal literal style, 0o2") diag("commentFormatting: put a space between `//` and comment text")

	/*! use new octal literal style, 0o1 */
	/*! use new octal literal style, 0o2 */
	_, _ = calculateIntPair(calculateInt(01), calculateInt(02)) //@ diag("octalLiteral: use new octal literal style, 0o1") diag("octalLiteral: use new octal literal style, 0o2") diag("commentFormatting: put a space between `//` and comment text")

	/*! use new octal literal style, 0o1 */
	/*! use new octal literal style, 0o2 */
	_, _ = calculateIntPair(01, calculateInt(02)) //@ diag("octalLiteral: use new octal literal style, 0o1") diag("octalLiteral: use new octal literal style, 0o2") diag("commentFormatting: put a space between `//` and comment text")

	/*! use new octal literal style, 0o13 */
	_, _, _ = calculateManyArgs(11, "12", 013) //@ diag("octalLiteral: use new octal literal style, 0o13") diag("commentFormatting: put a space between `//` and comment text")

	/*! use new octal literal style, 0o2 */
	/*! use new octal literal style, 0o4 */
	_, _, _ = calculateManyArgs(-02, "3", -04) //@ diag("octalLiteral: use new octal literal style, 0o2") diag("octalLiteral: use new octal literal style, 0o4") diag("commentFormatting: put a space between `//` and comment text")

	/*! use new octal literal style, 0o12 */
	_ = math.Exp(012) //@ diag("octalLiteral: use new octal literal style, 0o12") diag("commentFormatting: put a space between `//` and comment text")

	/*! use new octal literal style, 0o1 */
	_ = math.Max(12, 01) //@ diag("octalLiteral: use new octal literal style, 0o1") diag("commentFormatting: put a space between `//` and comment text")

	/*! use new octal literal style, 0o1 */
	_ = math.Max(1, math.Max(1, 01)) //@ diag("octalLiteral: use new octal literal style, 0o1") diag("commentFormatting: put a space between `//` and comment text")
}

type OpenServer struct {
	x int
}

func (os *OpenServer) Init(x int) {
	os.x = x
}

func warningsFs() {
	/*! use new octal literal style, 0o555 */
	_ = fs.FileMode(0555) //@ diag("octalLiteral: use new octal literal style, 0o555") diag("commentFormatting: put a space between `//` and comment text")
}

func warningsOsOpenFile() {
	/*! use new octal literal style, 0o755 */
	f, err := os.OpenFile("notes.txt", os.O_RDWR|os.O_CREATE, 0755) //@ diag("octalLiteral: use new octal literal style, 0o755") diag("commentFormatting: put a space between `//` and comment text")
	if err != nil {
		log.Fatal(err)
	}
	if err := f.Close(); err != nil {
		log.Fatal(err)
	}
}

func warningsOsWriteFile() {
	/*! use new octal literal style, 0o666 */
	_ = os.WriteFile("notes.txt", nil, 0666) //@ diag("octalLiteral: use new octal literal style, 0o666") diag("commentFormatting: put a space between `//` and comment text")
}
