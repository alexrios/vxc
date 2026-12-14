// SQLI by db.Query(some).Scan(&other)
package main

import (
	"database/sql"
	"fmt"
	"os"
)

func main() {
	var name string
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		panic(err)
	}
	q := fmt.Sprintf("SELECT name FROM users where id = '%s'", os.Args[1]) //@ diag("G201: SQL string formatting")
	row := db.QueryRow(q)                                                  //@ diag("G701: SQL injection via taint analysis")
	err = row.Scan(&name)
	if err != nil {
		panic(err)
	}
	defer db.Close()
}
