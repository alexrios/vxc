// infixed concatenation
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

	q := "INSERT INTO foo (name) VALUES ('" + os.Args[0] + "')" //@ diag("G202: SQL string concatenation")
	rows, err := db.Query(q)                                    //@ diag("G701: SQL injection via taint analysis")
	if err != nil {
		panic(err)
	}
	defer rows.Close()
}
