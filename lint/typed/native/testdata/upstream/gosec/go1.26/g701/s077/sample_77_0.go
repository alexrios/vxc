package main

import (
	"database/sql"
	"net/http"
)

func handler(db *sql.DB, r *http.Request) {
	var result string
	items := r.URL.Query()["items"]
	for i, item := range items {
		if i == 0 {
			result = item
		} else {
			result = result + "," + item
		}
	}
	query := "SELECT * FROM users WHERE id IN (" + result + ")" //@ diag("G202: SQL string concatenation")
	db.Query(query)                                             //@ diag("G701: SQL injection via taint analysis"), diag("G104: Errors unhandled")
}
