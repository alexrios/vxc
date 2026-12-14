// Format string without proper quoting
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
	q := fmt.Sprintf("SELECT * FROM foo where name = '%s'", os.Args[1]) //@ diag("G201: SQL string formatting")
	rows, err := db.Query(q)                                            //@ diag("G701: SQL injection via taint analysis")
	if err != nil {
		panic(err)
	}
	defer rows.Close()
}
