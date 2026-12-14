package main

import (
	"database/sql"
	"net/http"
)

func doubleDeref(s string) string {
	ptr1 := &s
	ptr2 := &ptr1
	return **ptr2
}

func handler(db *sql.DB, r *http.Request) {
	input := r.FormValue("id")
	result := doubleDeref(input)
	db.Query("DELETE FROM users WHERE id = '" + result + "'") //@ diag("G701: SQL injection via taint analysis"), diag("G202: SQL string concatenation"), diag("G104: Errors unhandled")
}
