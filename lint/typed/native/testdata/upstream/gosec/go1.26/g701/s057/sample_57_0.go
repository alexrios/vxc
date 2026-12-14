package main

import (
	"database/sql"
	"net/http"
)

func handler(db *sql.DB, r *http.Request) {
	parts := []string{"SELECT * FROM users WHERE id = "}
	parts = append(parts, r.FormValue("id"))
	db.Query(parts[0] + parts[1]) //@ diag("G701: SQL injection via taint analysis"), diag("G104: Errors unhandled")
}
