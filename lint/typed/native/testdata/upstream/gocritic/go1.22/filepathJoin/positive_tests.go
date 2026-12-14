package checker_test

import (
	"path/filepath"
)

func badArgs() {
	filename := "file.go"
	dir := "testdata"

	/*! "testdata/" contains a path separator */
	_ = filepath.Join("testdata/", filename) //@ diag("filepathJoin: \"testdata/\" contains a path separator") diag("commentFormatting: put a space between `//` and comment text")

	/*! "/file.go" contains a path separator */
	_ = filepath.Join(dir, "/file.go") //@ diag("filepathJoin: \"/file.go\" contains a path separator") diag("commentFormatting: put a space between `//` and comment text")

	/*! `\a\b.txt` contains a path separator */
	/*! `testdata\` contains a path separator */
	_ = filepath.Join(`testdata\`, `\a\b.txt`) //@ diag("filepathJoin: `\\a\\b.txt` contains a path separator") diag("filepathJoin: `testdata\\` contains a path separator") diag("commentFormatting: put a space between `//` and comment text")
}
