package main

import (
	"database/sql"
	"net/http"
)

func innerProcess(s string) string {
	return s + "_processed"
}

func outerProcess(input string) string {
	return innerProcess(input)
}

func handler(db *sql.DB, r *http.Request) {
	userInput := r.FormValue("input")
	result := outerProcess(userInput)
	db.Query("SELECT * FROM data WHERE value = '" + result + "'") //@ diag("G701: SQL injection via taint analysis"), diag("G202: SQL string concatenation"), diag("G104: Errors unhandled")
}
