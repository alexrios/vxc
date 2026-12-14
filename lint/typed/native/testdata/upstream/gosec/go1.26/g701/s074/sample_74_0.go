package main

import (
	"database/sql"
	"net/http"
)

func handler(db *sql.DB, r *http.Request) {
	var query string
	if r.Method == "POST" {
		if r.Header.Get("Content-Type") == "application/json" {
			query = r.FormValue("json_query")
		} else {
			query = r.FormValue("form_query")
		}
	} else {
		if r.URL.Query().Get("type") == "advanced" {
			query = r.URL.Query().Get("advanced_query")
		} else {
			query = r.URL.Query().Get("simple_query")
		}
	}
	sql := "SELECT * FROM data WHERE condition = '" + query + "'" //@ diag("G202: SQL string concatenation")
	db.Query(sql)                                                 //@ diag("G701: SQL injection via taint analysis"), diag("G104: Errors unhandled")
}
