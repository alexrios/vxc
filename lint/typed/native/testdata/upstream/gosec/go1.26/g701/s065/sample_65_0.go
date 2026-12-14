package main

import (
	"database/sql"
	"net/http"
)

func handler(db *sql.DB, r *http.Request) {
	var inputs [3]string
	inputs[0] = r.FormValue("id")
	query := "SELECT * FROM users WHERE id = '" + inputs[0] + "'" //@ diag("G202: SQL string concatenation")
	db.Query(query)                                               //@ diag("G701: SQL injection via taint analysis"), diag("G104: Errors unhandled")
}
