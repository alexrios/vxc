// strings.Builder fed with tainted input - should flag
package main

import (
	"database/sql"
	"os"
	"strings"
)

func main() {
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		panic(err)
	}
	var ph strings.Builder
	for _, a := range os.Args {
		ph.WriteString(a)
	}
	q := "SELECT col1 FROM table1 WHERE id IN (" + ph.String() + ")" //@ diag("G202: SQL string concatenation")
	rows, err := db.Query(q)
	if err != nil {
		panic(err)
	}
	defer rows.Close()
}
