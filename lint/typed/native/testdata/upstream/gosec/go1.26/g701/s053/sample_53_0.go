package main

import (
	"database/sql"
	"net/http"
)

func handler(db *sql.DB, r *http.Request) {
	query := ""
	if r != nil {
		query = "SELECT * FROM users WHERE id = " + r.FormValue("id")
	}
	db.Query(query) //@ diag("G701: SQL injection via taint analysis"), diag("G104: Errors unhandled")
}
