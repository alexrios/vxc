// Formatter from concatenation - risky
package main

import (
	"database/sql"
	"fmt"
	"os"
)

func main() {
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		panic(err)
	}
	base := "SELECT * FROM foo WHERE"
	q := fmt.Sprintf(base+" name = '%s'", os.Args[1]) //@ diag("G201: SQL string formatting")
	rows, err := db.Query(q)                          //@ diag("G701: SQL injection via taint analysis")
	if err != nil {
		panic(err)
	}
	defer rows.Close()
}
