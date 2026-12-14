package main

import (
	"database/sql"
	"net/http"
)

func handler(db *sql.DB, r *http.Request) {
	userInputs := map[string]string{
		"query": r.FormValue("q"),
	}
	query := "SELECT * FROM users WHERE name = '" + userInputs["query"] + "'" //@ diag("G202: SQL string concatenation")
	db.Query(query)                                                           //@ diag("G104: Errors unhandled")
}
