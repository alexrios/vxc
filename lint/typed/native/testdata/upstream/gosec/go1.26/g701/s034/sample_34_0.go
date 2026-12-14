package main

import (
	"database/sql"
	"net/http"
)

func extractString(val interface{}) string {
	if str, ok := val.(string); ok {
		return str
	}
	return ""
}

func handler(db *sql.DB, r *http.Request) {
	var data interface{} = r.FormValue("data")
	extracted := extractString(data)
	db.Query("SELECT * FROM data WHERE value = '" + extracted + "'") //@ diag("G701: SQL injection via taint analysis"), diag("G202: SQL string concatenation"), diag("G104: Errors unhandled")
}
