// multiple string concatenation
package main

import (
	"database/sql"
	"os"
)

func main() {
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		panic(err)
	}
	rows, err := db.Query("SELECT * FROM foo" + "WHERE name = " + os.Args[1]) //@ diag("G701: SQL injection via taint analysis"), diag("G202: SQL string concatenation")
	if err != nil {
		panic(err)
	}
	defer rows.Close()
}
