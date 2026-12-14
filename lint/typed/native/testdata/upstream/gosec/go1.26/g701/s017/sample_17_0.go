package main

import (
	"database/sql"
	"net/http"
)

func handler(db *sql.DB, r *http.Request) {
	input := r.FormValue("input")
	var result string
	for i := 0; i < 10; i++ {
		result = input + result
	}
	db.Query("SELECT * FROM data WHERE value = '" + result + "'") //@ diag("G701: SQL injection via taint analysis"), diag("G202: SQL string concatenation"), diag("G104: Errors unhandled")
}
