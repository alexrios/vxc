package main

import (
	"database/sql"
	"net/http"
)

func formatQuery(table string, id string) string {
	return "SELECT * FROM " + table + " WHERE id = " + id
}

func handler(db *sql.DB, r *http.Request) {
	userID := r.FormValue("id")
	query := formatQuery("users", userID)
	db.Query(query) //@ diag("G701: SQL injection via taint analysis"), diag("G104: Errors unhandled")
}
