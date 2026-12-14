package main

import (
	"database/sql"
	"net/http"
)

func handler(db *sql.DB, r *http.Request) {
	input := r.FormValue("data")
	bytes := []byte(input)
	query := "INSERT INTO logs VALUES ('" + string(bytes) + "')" //@ diag("G202: SQL string concatenation")
	db.Exec(query)                                               //@ diag("G104: Errors unhandled"), diag("G701: SQL injection via taint analysis")
}
