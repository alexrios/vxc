package main

import (
	"database/sql"
	"net/http"
)

func handler(db *sql.DB, r *http.Request) {
	var id string
	switch r.Method {
	case "GET":
		id = r.URL.Query().Get("id")
	case "POST":
		id = r.FormValue("id")
	case "PUT":
		id = r.Header.Get("X-ID")
	default:
		id = "default"
	}
	query := "SELECT * FROM users WHERE id = '" + id + "'" //@ diag("G202: SQL string concatenation")
	db.Query(query)                                        //@ diag("G701: SQL injection via taint analysis"), diag("G104: Errors unhandled")
}
