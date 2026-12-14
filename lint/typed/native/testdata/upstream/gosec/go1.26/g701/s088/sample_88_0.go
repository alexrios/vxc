package main

import (
	"database/sql"
	"net/http"
)

func getUserInput(r *http.Request) string {
	return r.FormValue("input")
}

func handler(db *sql.DB, r *http.Request) {
	userInput := getUserInput(r)
	query := "SELECT * FROM users WHERE name = '" + userInput + "'" //@ diag("G202: SQL string concatenation")
	db.Query(query)                                                 //@ diag("G701: SQL injection via taint analysis"), diag("G104: Errors unhandled")
}
