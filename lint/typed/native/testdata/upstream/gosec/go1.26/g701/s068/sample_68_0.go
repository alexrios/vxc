package main

import (
	"database/sql"
	"net/http"
)

func handler(db *sql.DB, r *http.Request) {
	var data string
	if r.Method == "POST" {
		data = r.FormValue("data")
	}
	if data != "" {
		query := "SELECT * FROM users WHERE data = '" + data + "'" //@ diag("G202: SQL string concatenation")
		db.Query(query)                                            //@ diag("G701: SQL injection via taint analysis"), diag("G104: Errors unhandled")
	}
}
