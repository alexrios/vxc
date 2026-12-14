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
	query := "SELECT * FROM album WHERE id = "
	query = query + os.Args[0]   // risky reassignment concatenation //@ diag("G202: SQL string concatenation")
	rows, err := db.Query(query) //@ diag("G701: SQL injection via taint analysis")
	if err != nil {
		panic(err)
	}
	defer rows.Close()
}
