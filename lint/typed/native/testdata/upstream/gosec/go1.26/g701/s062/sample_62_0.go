package main

import (
	"database/sql"
	"net/http"
)

func handler(db *sql.DB, r *http.Request) {
	userInput := r.FormValue("id")
	ptr := &userInput
	query := "SELECT * FROM users WHERE id = '" + *ptr + "'" //@ diag("G202: SQL string concatenation")
	db.Query(query)                                          //@ diag("G701: SQL injection via taint analysis"), diag("G104: Errors unhandled")
}
