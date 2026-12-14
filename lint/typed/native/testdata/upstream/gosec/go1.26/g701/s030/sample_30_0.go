package main

import (
	"database/sql"
	"net/http"
)

func derefString(ptr *string) string {
	return *ptr
}

func handler(db *sql.DB, r *http.Request) {
	input := r.FormValue("id")
	value := derefString(&input)
	db.Query("DELETE FROM users WHERE id = " + value) //@ diag("G701: SQL injection via taint analysis"), diag("G202: SQL string concatenation"), diag("G104: Errors unhandled")
}
