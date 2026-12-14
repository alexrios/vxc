package main

import (
	"database/sql"
	"net/http"
	"net/url"
)

func handler(db *sql.DB, r *http.Request) {
	userInput := r.FormValue("data")
	sanitized := url.QueryEscape(userInput)
	db.Query("SELECT * FROM data WHERE value = '" + sanitized + "'") //@ diag("G701: SQL injection via taint analysis"), diag("G202: SQL string concatenation"), diag("G104: Errors unhandled")
}
