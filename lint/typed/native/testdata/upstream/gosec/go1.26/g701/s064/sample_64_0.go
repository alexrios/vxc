package main

import (
	"database/sql"
	"net/http"
)

func getData(r *http.Request) (string, error) {
	return r.FormValue("id"), nil
}

func handler(db *sql.DB, r *http.Request) {
	var id string
	if true {
		id, _ = getData(r)
	} else {
		id = "default"
	}
	query := "SELECT * FROM users WHERE id = '" + id + "'" //@ diag("G202: SQL string concatenation")
	db.Query(query)                                        //@ diag("G701: SQL injection via taint analysis"), diag("G104: Errors unhandled")
}
