package main

import (
	"database/sql"
	"net/http"
)

func multiReturn(input string) (string, string, error) {
	return input, "safe", nil
}

func handler(db *sql.DB, r *http.Request) {
	userInput := r.FormValue("data")
	result1, result2, _ := multiReturn(userInput)
	db.Query("SELECT * FROM data WHERE v1 = '" + result1 + "' AND v2 = '" + result2 + "'") //@ diag("G701: SQL injection via taint analysis"), diag("G202: SQL string concatenation"), diag("G104: Errors unhandled")
}
