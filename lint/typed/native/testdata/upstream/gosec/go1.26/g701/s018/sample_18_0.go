package main

import (
	"database/sql"
	"net/http"
)

func handler(db *sql.DB, r *http.Request) {
	input := r.FormValue("id")
	ptr := &input
	query := "DELETE FROM users WHERE id = " + *ptr //@ diag("G202: SQL string concatenation")
	db.Exec(query)                                  //@ diag("G104: Errors unhandled"), diag("G701: SQL injection via taint analysis")
}
