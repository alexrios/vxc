package main

import (
	"database/sql"
	"net/http"
)

func buildQuery(userInput string) string {
	return "SELECT * FROM users WHERE name = '" + userInput + "'"
}

func handler(db *sql.DB, r *http.Request) {
	name := r.FormValue("name")
	query := buildQuery(name)
	db.Query(query) //@ diag("G701: SQL injection via taint analysis"), diag("G104: Errors unhandled")
}
