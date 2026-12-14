package main

import (
	"database/sql"
	"net/http"
)

func conditionalProcess(input string, mode int) string {
	var result string
	switch mode {
	case 1:
		result = input + "_mode1"
	case 2:
		result = input + "_mode2"
	default:
		result = input + "_default"
	}
	return result
}

func handler(db *sql.DB, r *http.Request) {
	userInput := r.FormValue("input")
	processed := conditionalProcess(userInput, 1)
	db.Query("SELECT * FROM data WHERE value = '" + processed + "'") //@ diag("G701: SQL injection via taint analysis"), diag("G202: SQL string concatenation"), diag("G104: Errors unhandled")
}
