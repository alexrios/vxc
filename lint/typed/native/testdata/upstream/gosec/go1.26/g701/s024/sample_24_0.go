package main

import (
	"database/sql"
	"net/http"
)

func selectTable(isAdmin bool, userID string) string {
	var table string
	if isAdmin {
		table = "admin_" + userID
	} else {
		table = "user_" + userID
	}
	return table
}

func handler(db *sql.DB, r *http.Request) {
	id := r.FormValue("id")
	table := selectTable(false, id)
	db.Query("SELECT * FROM " + table) //@ diag("G701: SQL injection via taint analysis"), diag("G202: SQL string concatenation"), diag("G104: Errors unhandled")
}
