package main

import (
	"database/sql"
	"net/http"
)

func handler(db *sql.DB, r *http.Request) {
	name := r.FormValue("name")
	email := r.FormValue("email")
	query := buildUserQuery(name, email)
	db.Query(query) //@ diag("G701: SQL injection via taint analysis"), diag("G104: Errors unhandled")
}

func buildUserQuery(name, email string) string {
	return combineFields("users", name, email)
}

func combineFields(table, field1, field2 string) string {
	return "SELECT * FROM " + table + " WHERE name = '" + field1 + "' OR email = '" + field2 + "'"
}
