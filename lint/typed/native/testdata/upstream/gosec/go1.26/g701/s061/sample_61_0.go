package main

import (
	"database/sql"
	"net/http"
)

func handler(db *sql.DB, r *http.Request) {
	inputs := []string{r.FormValue("a"), r.FormValue("b")}
	subset := inputs[0:1]
	query := "SELECT * FROM users WHERE id = '" + subset[0] + "'" //@ diag("G202: SQL string concatenation")
	db.Query(query)                                               //@ diag("G701: SQL injection via taint analysis"), diag("G104: Errors unhandled")
}
