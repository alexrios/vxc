package main

import (
	"database/sql"
	"net/http"
)

func handler(db *sql.DB, r *http.Request) {
	userInput := r.FormValue("query")
	var query string

	admin := r.Header.Get("X-Admin") == "true"
	if admin {
		query = "SELECT * FROM admin WHERE " + userInput
	} else {
		query = "SELECT * FROM users WHERE " + userInput
	}

	db.Query(query) //@ diag("G701: SQL injection via taint analysis"), diag("G104: Errors unhandled")
}
