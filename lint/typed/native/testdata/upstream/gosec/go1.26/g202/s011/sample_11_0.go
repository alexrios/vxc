// Exec match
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
	result, err := db.Exec("select * from foo where name = " + os.Args[1]) //@ diag("G701: SQL injection via taint analysis"), diag("G202: SQL string concatenation")
	if err != nil {
		panic(err)
	}
	fmt.Println(result)
}
